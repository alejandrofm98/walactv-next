import { Component, ElementRef, Input, computed, effect, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import type { CatalogItem, LiveGuideProgram } from '../../models';
import type { LibraryComponent } from './library.component';

interface GuideHour { time: number; label: string; left: number; }
interface GuideBlock { key: string; title: string; left: number; width: number; time: string; current: boolean; past: boolean; }
interface GuideRow { item: CatalogItem; blocks: GuideBlock[]; }

const HOUR_WIDTH = 144;
const WINDOW_HOURS = 10;
const WINDOW_START_OFFSET_HOURS = -2;

@Component({
  selector: 'wtv-library-guide',
  standalone: true,
  imports: [RouterLink],
  templateUrl: './library-live-guide.component.html',
  styleUrl: './library-live-guide.component.css',
})
export class LibraryLiveGuideComponent {
  @Input({ required: true }) host!: LibraryComponent;

  readonly hourWidth = HOUR_WIDTH;
  readonly trackWidth = HOUR_WIDTH * WINDOW_HOURS;

  private readonly scroller = viewChild<ElementRef<HTMLElement>>('scroller');
  private readonly sentinel = viewChild<ElementRef<HTMLElement>>('sentinel');
  private readonly timeFormatter = new Intl.DateTimeFormat('es-ES', { hour: '2-digit', minute: '2-digit' });
  private readonly dayFormatter = new Intl.DateTimeFormat('es-ES', { weekday: 'short', day: 'numeric' });
  private scrolledToNow = false;

  readonly currentNow = computed(() => this.host.liveClock());
  readonly windowStart = computed(() => {
    const base = new Date(this.currentNow());
    base.setMinutes(0, 0, 0);
    base.setHours(base.getHours() + WINDOW_START_OFFSET_HOURS);
    return base.getTime();
  });
  readonly windowEnd = computed(() => this.windowStart() + WINDOW_HOURS * 3600000);

  readonly visibleLive = computed(() => this.host.visibleCatalogItems().filter(item => item.kind === 'live'));
  readonly missingCount = computed(() => this.visibleLive().filter(item => !this.host.liveGuideFor(item)).length);
  readonly canLoadMore = computed(() => {
    this.host.liveClock();
    return this.missingCount() > 0 && this.host.runtimeSupports('live-guide-batch') && Date.now() >= this.host.liveGuideCooldownUntil();
  });

  readonly hours = computed<GuideHour[]>(() => {
    const values: GuideHour[] = [];
    const start = this.windowStart();
    for (let index = 0; index <= WINDOW_HOURS; index++) {
      const time = start + index * 3600000;
      values.push({ time, label: this.hourLabel(new Date(time)), left: index * HOUR_WIDTH });
    }
    return values;
  });

  readonly nowLeft = computed<number | null>(() => {
    const now = this.currentNow(), start = this.windowStart(), end = this.windowEnd();
    if (now < start || now > end) return null;
    return (now - start) / (end - start) * this.trackWidth;
  });

  readonly windowLabel = computed(() => `${this.timeFormatter.format(new Date(this.windowStart()))} – ${this.timeFormatter.format(new Date(this.windowEnd()))}`);

  readonly rows = computed<GuideRow[]>(() => {
    const rows: GuideRow[] = [];
    const now = this.currentNow(), start = this.windowStart(), end = this.windowEnd();
    const span = end - start;
    for (const item of this.visibleLive()) {
      const programs = this.programsFor(item);
      if (!programs.length) continue;
      const blocks: GuideBlock[] = [];
      programs.forEach((program, index) => {
        const starts = Date.parse(program.startsAt), ends = Date.parse(program.endsAt);
        if (!Number.isFinite(starts) || !Number.isFinite(ends) || ends <= starts || ends <= start || starts >= end) return;
        const clippedStart = Math.max(starts, start);
        const clippedEnd = Math.min(ends, end);
        const left = (clippedStart - start) / span * this.trackWidth;
        const width = Math.max(22, (clippedEnd - clippedStart) / span * this.trackWidth - 2);
        blocks.push({
          key: `${item.id}:${index}:${starts}`,
          title: program.title,
          left,
          width,
          time: this.programTime(program),
          current: starts <= now && now < ends,
          past: ends <= now,
        });
      });
      if (blocks.length) rows.push({ item, blocks });
    }
    return rows;
  });

  constructor() {
    effect(() => {
      const rows = this.rows();
      const scroller = this.scroller()?.nativeElement;
      if (!rows.length || !scroller || this.scrolledToNow) return;
      this.scrolledToNow = true;
      requestAnimationFrame(() => {
        const now = this.nowLeft();
        if (now === null) return;
        scroller.scrollLeft = Math.max(0, now - Math.min(140, window.innerWidth * 0.18));
      });
    });

    effect((onCleanup) => {
      const sentinel = this.sentinel()?.nativeElement;
      if (!sentinel || typeof IntersectionObserver === 'undefined') return;
      const observer = new IntersectionObserver(entries => {
        if (!entries.some(entry => entry.isIntersecting)) return;
        if (!this.canLoadMore() || this.host.liveGuidesLoading()) return;
        this.host.loadMoreLiveGuides();
      }, { rootMargin: '120px' });
      observer.observe(sentinel);
      onCleanup(() => observer.disconnect());
    });
  }

  private programsFor(item: CatalogItem): LiveGuideProgram[] {
    const guide = this.host.liveGuideFor(item);
    if (!guide) return [];
    if (guide.programs?.length) return guide.programs;
    return [guide.current, guide.next].filter((program): program is LiveGuideProgram => !!program);
  }

  private hourLabel(date: Date): string {
    const label = this.timeFormatter.format(date);
    return date.getHours() === 0 ? `${this.dayFormatter.format(date)} · ${label}` : label;
  }

  private programTime(program: LiveGuideProgram): string {
    const starts = new Date(program.startsAt), ends = new Date(program.endsAt);
    if (!Number.isFinite(starts.getTime()) || !Number.isFinite(ends.getTime())) return '';
    return `${this.timeFormatter.format(starts)} – ${this.timeFormatter.format(ends)}`;
  }
}

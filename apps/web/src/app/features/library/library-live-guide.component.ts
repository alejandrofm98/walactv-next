import { Component, ElementRef, HostListener, Input, afterRenderEffect, computed, effect, signal, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import type { CatalogItem, LiveGuideProgram } from '../../models';
import type { LibraryComponent } from './library.component';

interface GuideHour { time: number; label: string; left: number; }
interface GuideScrubberTick { time: number; label: string; left: number; major: boolean; first: boolean; last: boolean; }
interface GuideBlock {
  key: string;
  title: string;
  time: string;
  left: number;
  width: number;
  widthCss: string;
  current: boolean;
  past: boolean;
  tiny: boolean;
  clippedLeft: boolean;
  clippedRight: boolean;
  program: LiveGuideProgram;
}
interface GuideVariant { item: CatalogItem; quality: string; rank: number; }
interface GuideGroup { key: string; title: string; category: string; variants: GuideVariant[]; programs: LiveGuideProgram[]; }
interface GuideRow { key: string; item: CatalogItem; group: GuideGroup; blocks: GuideBlock[]; }
interface SelectedGuideProgram {
  program: LiveGuideProgram;
  groupKey: string;
  groupTitle: string;
  category: string;
  variants: GuideVariant[];
  selectedItemId: string;
}
interface SelectedGuideState extends SelectedGuideProgram {
  item: CatalogItem;
  selectedVariant: GuideVariant;
  live: boolean;
  future: boolean;
  progress: number | null;
  timeLabel: string;
  durationLabel: string;
  description: string;
}

const HOUR_MS = 60 * 60 * 1000;
const WINDOW_MS = 4 * HOUR_MS;
const DAY_MS = 24 * HOUR_MS;
const SCRUB_STEP_MS = 5 * 60 * 1000;

function localDayStart(timestamp: number): number {
  const date = new Date(timestamp);
  date.setHours(0, 0, 0, 0);
  return date.getTime();
}

function guideDayStart(timestamp: number): number {
  let start = localDayStart(timestamp) + 6 * HOUR_MS;
  if (timestamp < start) start -= DAY_MS;
  return start;
}

function clampWindowStart(timestamp: number, dayStart: number): number {
  const max = dayStart + DAY_MS - WINDOW_MS;
  return Math.max(dayStart, Math.min(max, Math.round(timestamp / SCRUB_STEP_MS) * SCRUB_STEP_MS));
}

function initialWindowStart(now: number): number {
  const dayStart = guideDayStart(now);
  const date = new Date(now);
  date.setMinutes(0, 0, 0);
  date.setHours(date.getHours() - 1);
  return clampWindowStart(date.getTime(), dayStart);
}

function qualityRank(quality: string): number {
  switch (quality) {
    case '8K': return 6;
    case '4K': return 5;
    case 'FHD': return 4;
    case 'HD': return 3;
    case 'SD': return 2;
    default: return 1;
  }
}

function hashString(value: string): string {
  let hash = 2166136261;
  for (let index = 0; index < value.length; index++) {
    hash ^= value.charCodeAt(index);
    hash = Math.imul(hash, 16777619);
  }
  return (hash >>> 0).toString(36);
}

@Component({
  selector: 'wtv-library-guide',
  standalone: true,
  imports: [RouterLink],
  templateUrl: './library-live-guide.component.html',
  styleUrl: './library-live-guide.component.css',
})
export class LibraryLiveGuideComponent {
  @Input({ required: true }) host!: LibraryComponent;

  private readonly scroller = viewChild<ElementRef<HTMLElement>>('scroller');
  private readonly sentinel = viewChild<ElementRef<HTMLElement>>('sentinel');
  private readonly axis = viewChild<ElementRef<HTMLElement>>('guideAxis');
  private readonly timeFormatter = new Intl.DateTimeFormat('es-ES', { hour: '2-digit', minute: '2-digit' });
  private readonly dayFormatter = new Intl.DateTimeFormat('es-ES', { weekday: 'long', day: 'numeric', month: 'short' });

  private readonly variantMenu = viewChild<ElementRef<HTMLElement>>('variantMenu');
  private variantTriggerElement: HTMLElement | null = null;
  private variantMenuFocusKey: string | null = null;
  private scrubTrack: HTMLElement | null = null;
  private scrubDragging = false;
  private scrubOffsetMs = 0;
  private scrubPointerId: number | null = null;
  private guideDragging = false;
  private guideMoved = false;
  private guideStartX = 0;
  private guideStartWindow = 0;
  private guidePointerId: number | null = null;
  private suppressClick = false;
  private wheelAccum = 0;

  readonly currentNow = computed(() => this.host.liveClock());
  readonly dayStart = computed(() => guideDayStart(this.currentNow()));
  readonly dayEnd = computed(() => this.dayStart() + DAY_MS);
  readonly windowStart = signal(initialWindowStart(Date.now()));
  readonly windowEnd = computed(() => this.windowStart() + WINDOW_MS);

  readonly selectedVariants = signal<Record<string, string>>({});
  readonly openVariantsKey = signal<string | null>(null);
  readonly selectedProgram = signal<SelectedGuideProgram | null>(null);
  readonly guidePanning = signal(false);
  readonly dayOpen = signal(typeof window === 'undefined' || window.innerWidth > 760);

  readonly visibleLive = computed(() => this.host.visibleCatalogItems().filter(item => item.kind === 'live'));
  readonly missingCount = computed(() => this.visibleLive().filter(item => this.host.liveGuideNeedsLoad(item)).length);
  readonly canLoadMore = computed(() => {
    this.host.liveClock();
    return this.missingCount() > 0 && this.host.runtimeSupports('live-guide-batch') && Date.now() >= this.host.liveGuideCooldownUntil();
  });

  readonly hours = computed<GuideHour[]>(() => {
    const start = this.windowStart();
    const values: GuideHour[] = [];
    for (let index = 0; index < 4; index++) {
      const time = start + index * HOUR_MS;
      values.push({ time, label: this.formatTime(time), left: index * 25 });
    }
    return values;
  });

  readonly nowPosition = computed<number | null>(() => {
    const now = this.currentNow(), start = this.windowStart(), end = this.windowEnd();
    if (now < start || now >= end) return null;
    return ((now - start) / WINDOW_MS) * 100;
  });

  readonly nowInWindow = computed(() => this.nowPosition() !== null);
  readonly nowTimeLabel = computed(() => this.formatTime(this.currentNow()));
  readonly windowLeftPct = computed(() => ((this.windowStart() - this.dayStart()) / DAY_MS) * 100);
  readonly windowWidthPct = computed(() => (WINDOW_MS / DAY_MS) * 100);
  readonly nowDayPct = computed(() => {
    const now = this.currentNow(), start = this.dayStart();
    return Math.max(0, Math.min(100, ((now - start) / DAY_MS) * 100));
  });
  readonly canGoPrev = computed(() => this.windowStart() > this.dayStart());
  readonly canGoNext = computed(() => this.windowStart() < this.dayEnd() - WINDOW_MS);

  readonly rangeLabel = computed(() => {
    const start = this.windowStart(), end = this.windowEnd();
    const today = localDayStart(this.currentNow());
    const suffix = localDayStart(start) !== today || localDayStart(end) !== today ? ' (+1)' : '';
    return `${this.formatTime(start)} – ${this.formatTime(end)}${suffix}`;
  });

  readonly dayLabel = computed(() => {
    const startDay = localDayStart(this.windowStart());
    const today = localDayStart(this.currentNow());
    const label = this.dayFormatter.format(new Date(this.windowStart())).replace(',', '');
    if (startDay === today) return `Hoy · ${label}`;
    if (startDay === today + DAY_MS) return `Mañana · ${label}`;
    if (startDay === today - DAY_MS) return `Ayer · ${label}`;
    return label;
  });

  readonly scrubberTicks = computed<GuideScrubberTick[]>(() => {
    const start = this.dayStart(), end = this.dayEnd();
    const today = localDayStart(this.currentNow());
    const ticks: GuideScrubberTick[] = [];
    let index = 0;
    for (let time = start; time <= end; time += 3 * HOUR_MS, index++) {
      const suffix = localDayStart(time) !== today ? ' +1' : '';
      ticks.push({
        time,
        label: `${this.formatTime(time)}${suffix}`,
        left: ((time - start) / DAY_MS) * 100,
        major: index % 2 === 0,
        first: time === start,
        last: time === end,
      });
    }
    return ticks;
  });

  readonly groups = computed<GuideGroup[]>(() => {
    const serverGrouped = this.host.liveGuideGrouped();
    const groups = new Map<string, GuideGroup>();
    for (const item of this.visibleLive()) {
      const programs = this.programsFor(item);
      if (!programs.length) continue;
      const signature = serverGrouped ? `item:${item.id}` : this.programsSignature(programs);
      if (!signature) continue;
      const members = serverGrouped && item.variants?.length ? item.variants : [item];
      let group = groups.get(signature);
      if (!group) {
        group = {
          key: serverGrouped ? `item-${item.id}` : hashString(signature),
          title: this.cleanGroupTitle(item.title),
          category: this.host.categoryName(item.categoryId),
          variants: [],
          programs,
        };
        groups.set(signature, group);
      }
      for (const member of members) {
        if (group.variants.some(variant => variant.item.id === member.id)) continue;
        const quality = this.host.qualityLabel(member);
        group.variants.push({ item: member, quality, rank: qualityRank(quality) });
      }
    }
    const result: GuideGroup[] = [];
    for (const group of groups.values()) {
      group.variants.sort((left, right) => right.rank - left.rank || left.item.id.localeCompare(right.item.id));
      const primary = group.variants[0];
      group.title = this.cleanGroupTitle(primary.item.title);
      group.category = this.host.categoryName(primary.item.categoryId);
      if (!group.variants.some(variant => variant.item.id === this.selectedVariants()[group.key])) {
        // primary is the default variant; no need to write a selection until the user picks one
      }
      result.push(group);
    }
    return result;
  });

  readonly openVariantRow = computed<GuideRow | null>(() => {
    const key = this.openVariantsKey();
    if (!key) return null;
    return this.rows().find(row => row.group.key === key) ?? null;
  });

  readonly rows = computed<GuideRow[]>(() => {
    const start = this.windowStart(), end = this.windowEnd(), now = this.currentNow();
    const selected = this.selectedVariants();
    const rows: GuideRow[] = [];
    for (const group of this.groups()) {
      const item = group.variants.find(variant => variant.item.id === selected[group.key])?.item || group.variants[0].item;
      const blocks: GuideBlock[] = [];
      group.programs.forEach((program, index) => {
        const starts = Date.parse(program.startsAt), ends = Date.parse(program.endsAt);
        if (!Number.isFinite(starts) || !Number.isFinite(ends) || ends <= starts || ends <= start || starts >= end) return;
        const clippedStart = Math.max(starts, start);
        const clippedEnd = Math.min(ends, end);
        const left = ((clippedStart - start) / WINDOW_MS) * 100;
        const width = ((clippedEnd - clippedStart) / WINDOW_MS) * 100;
        blocks.push({
          key: `${group.key}:${index}:${starts}`,
          title: program.title,
          time: this.programTime(program),
          left,
          width,
          widthCss: `calc(${width}% - 4px)`,
          current: starts <= now && now < ends,
          past: ends <= now,
          tiny: width < 5.5,
          clippedLeft: starts < start,
          clippedRight: ends > end,
          program,
        });
      });
      if (blocks.length) rows.push({ key: group.key, item, group, blocks });
    }
    return rows;
  });

  readonly selectedState = computed<SelectedGuideState | null>(() => {
    const selected = this.selectedProgram();
    if (!selected) return null;
    const now = this.currentNow();
    const starts = Date.parse(selected.program.startsAt), ends = Date.parse(selected.program.endsAt);
    const selectedVariant = selected.variants.find(variant => variant.item.id === selected.selectedItemId) || selected.variants[0];
    const item = selectedVariant.item;
    const live = Number.isFinite(starts) && Number.isFinite(ends) && starts <= now && now < ends;
    const future = Number.isFinite(starts) && now < starts;
    const progress = live ? Math.max(0, Math.min(100, Math.round((now - starts) * 100 / (ends - starts)))) : null;
    return {
      ...selected,
      item,
      selectedVariant,
      live,
      future,
      progress,
      timeLabel: `${this.formatTime(starts)} – ${this.formatTime(ends)}`,
      durationLabel: this.durationLabel(starts, ends),
      description: selected.program.description?.trim() || 'Sin sinopsis disponible para este programa.',
    };
  });

  constructor() {
    effect(() => {
      const day = this.dayStart();
      this.windowStart.update(start => clampWindowStart(start, day));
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

    afterRenderEffect(() => {
      const row = this.openVariantRow();
      const menu = this.variantMenu()?.nativeElement;
      if (!row || !menu) return;
      this.positionVariantMenu(menu);
      if (this.variantMenuFocusKey === row.group.key) return;
      this.variantMenuFocusKey = row.group.key;
      const target = menu.querySelector<HTMLElement>('.tv-guide-variant-option.is-selected')
        || menu.querySelector<HTMLElement>('.tv-guide-variant-option');
      this.focusVariantOption(target);
    });
  }

  private focusVariantOption(target: HTMLElement | null): void {
    if (!target) return;
    target.focus({ preventScroll: true });
    target.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }

  private programsFor(item: CatalogItem): LiveGuideProgram[] {
    const guide = this.host.liveGuideFor(item);
    if (!guide) return [];
    if (guide.programs?.length) return guide.programs;
    return [guide.current, guide.next].filter((program): program is LiveGuideProgram => !!program);
  }

  private programsSignature(programs: LiveGuideProgram[]): string {
    const sample = programs.slice(0, 24).map(program => `${program.startsAt}|${program.endsAt}|${program.title}`).join('\n');
    return sample ? `${programs.length}\n${sample}` : '';
  }

  private cleanGroupTitle(rawTitle: string): string {
    let title = this.host.displayTitle(rawTitle, 'live');
    title = title.replace(/[\p{Lm}\p{No}]/gu, ' ');
    title = title.replace(/^\s*(?:ES|AV|TV|GO|VO|M\+|MPlus|TF|PRIME|PLAYER|ATRES|4K|8K)\s*:\s*/i, '');
    title = title.replace(/\b(?:8K|4K|UHD|FHD|HD|SD|RAW|3840P|2160P|1080P|720P)\b/gi, ' ');
    title = title.replace(/\s+/g, ' ').trim();
    return title || this.host.displayTitle(rawTitle, 'live');
  }

  private formatTime(timestamp: number): string {
    return this.timeFormatter.format(new Date(timestamp));
  }

  private programTime(program: LiveGuideProgram): string {
    return `${this.formatTime(Date.parse(program.startsAt))} – ${this.formatTime(Date.parse(program.endsAt))}`;
  }

  private durationLabel(starts: number, ends: number): string {
    const minutes = Math.max(0, Math.round((ends - starts) / 60000));
    const hours = Math.floor(minutes / 60), rest = minutes % 60;
    if (!hours) return `${rest} min`;
    return rest ? `${hours} h ${rest} min` : `${hours} h`;
  }

  private setWindowStart(timestamp: number): void {
    this.windowStart.set(clampWindowStart(timestamp, this.dayStart()));
  }

  stepWindow(direction: number): void {
    this.setWindowStart(this.windowStart() + direction * WINDOW_MS);
  }

  goNow(): void {
    this.setWindowStart(initialWindowStart(this.currentNow()));
  }

  openVariants(row: GuideRow, event: Event): void {
    event.preventDefault();
    event.stopPropagation();
    if (this.openVariantsKey() === row.group.key) {
      this.closeVariants(true);
      return;
    }
    this.variantTriggerElement = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    this.variantMenuFocusKey = null;
    this.openVariantsKey.set(row.group.key);
  }

  closeVariants(restoreFocus = false): void {
    const trigger = this.variantTriggerElement;
    this.openVariantsKey.set(null);
    this.variantTriggerElement = null;
    this.variantMenuFocusKey = null;
    if (restoreFocus && trigger?.isConnected) trigger.focus({ preventScroll: true });
  }

  private positionVariantMenu(menu: HTMLElement): void {
    const trigger = this.variantTriggerElement;
    if (!trigger || !trigger.isConnected) {
      this.closeVariants(false);
      return;
    }
    const rect = trigger.getBoundingClientRect();
    const viewportWidth = document.documentElement.clientWidth || window.innerWidth;
    const viewportHeight = window.innerHeight;
    if (rect.bottom <= 0 || rect.top >= viewportHeight || rect.right <= 0 || rect.left >= viewportWidth) {
      this.closeVariants(false);
      return;
    }
    const margin = 8, gap = 6;
    menu.style.maxHeight = 'none';
    const naturalHeight = menu.getBoundingClientRect().height;
    const spaceBelow = Math.max(0, viewportHeight - rect.bottom - gap - margin);
    const spaceAbove = Math.max(0, rect.top - gap - margin);
    const placeAbove = naturalHeight > spaceBelow && (spaceAbove >= naturalHeight || spaceAbove > spaceBelow);
    const available = placeAbove ? spaceAbove : spaceBelow;
    const maxInViewport = Math.max(0, viewportHeight - margin * 2);
    const height = Math.min(naturalHeight, available > 0 ? available : maxInViewport);
    const rawTop = placeAbove ? rect.top - gap - height : rect.bottom + gap;
    const top = Math.max(margin, Math.min(viewportHeight - margin - height, rawTop));
    const menuWidth = menu.getBoundingClientRect().width || Math.min(300, viewportWidth - margin * 2);
    const left = Math.max(margin, Math.min(viewportWidth - margin - menuWidth, rect.left));
    menu.style.maxHeight = `${Math.round(height)}px`;
    menu.style.top = `${Math.round(top)}px`;
    menu.style.left = `${Math.round(left)}px`;
    menu.style.visibility = 'visible';
  }

  private repositionVariantMenu(): void {
    if (!this.openVariantsKey()) return;
    const menu = this.variantMenu()?.nativeElement;
    if (menu) this.positionVariantMenu(menu);
  }

  onGuideViewportChange(): void {
    this.repositionVariantMenu();
  }

  onVariantMenuKeydown(event: KeyboardEvent): void {
    const menu = this.variantMenu()?.nativeElement;
    if (!menu) return;
    const options = Array.from(menu.querySelectorAll<HTMLElement>('.tv-guide-variant-option:not([disabled])'));
    if (!options.length) return;
    const currentIndex = options.indexOf(document.activeElement as HTMLElement);
    let nextIndex: number | null = null;
    switch (event.key) {
      case 'ArrowDown': nextIndex = currentIndex < 0 ? 0 : (currentIndex + 1) % options.length; break;
      case 'ArrowUp': nextIndex = currentIndex <= 0 ? options.length - 1 : currentIndex - 1; break;
      case 'Home': nextIndex = 0; break;
      case 'End': nextIndex = options.length - 1; break;
      case 'Tab': this.closeVariants(true); return;
      default: return;
    }
    event.preventDefault();
    event.stopPropagation();
    this.focusVariantOption(options[nextIndex] ?? null);
  }

  chooseVariant(groupKey: string, itemId: string): void {
    this.selectedVariants.update(values => ({ ...values, [groupKey]: itemId }));
    this.closeVariants(true);
    const selected = this.selectedProgram();
    if (selected?.groupKey === groupKey) this.selectedProgram.set({ ...selected, selectedItemId: itemId });
  }

  onBlockClick(event: Event, row: GuideRow, block: GuideBlock): void {
    if (this.suppressClick) {
      event.preventDefault();
      event.stopPropagation();
      return;
    }
    this.closeVariants(false);
    this.selectedProgram.set({
      program: block.program,
      groupKey: row.group.key,
      groupTitle: row.group.title,
      category: row.group.category,
      variants: row.group.variants,
      selectedItemId: row.item.id,
    });
  }

  closeProgram(): void {
    this.selectedProgram.set(null);
  }

  onChannelClick(row: GuideRow, event: Event): void {
    this.host.rememberLiveRecent(row.item);
    this.host.rememberCatalogContext(event as MouseEvent, row.item.kind + ':' + row.item.id);
  }

  onPlayClick(item: CatalogItem, event: Event): void {
    this.host.rememberLiveRecent(item);
    this.host.rememberCatalogContext(event as MouseEvent, item.kind + ':' + item.id);
    this.closeProgram();
  }

  onScrubPointerDown(event: PointerEvent): void {
    if (event.button !== 0) return;
    const track = event.currentTarget as HTMLElement;
    this.scrubTrack = track;
    const minute = this.scrubTimeAt(event.clientX);
    if (minute >= this.windowStart() && minute <= this.windowEnd()) {
      this.scrubOffsetMs = minute - this.windowStart();
    } else {
      this.scrubOffsetMs = WINDOW_MS / 2;
    }
    this.scrubDragging = true;
    this.scrubPointerId = event.pointerId;
    track.setPointerCapture?.(event.pointerId);
    this.setWindowStart(minute - this.scrubOffsetMs);
    event.preventDefault();
  }

  onScrubPointerMove(event: PointerEvent): void {
    if (!this.scrubDragging || event.pointerId !== this.scrubPointerId) return;
    this.setWindowStart(this.scrubTimeAt(event.clientX) - this.scrubOffsetMs);
  }

  onScrubPointerUp(event: PointerEvent): void {
    if (!this.scrubDragging) return;
    this.scrubDragging = false;
    if (event.pointerId === this.scrubPointerId) this.scrubTrack?.releasePointerCapture?.(event.pointerId);
    this.scrubPointerId = null;
  }

  onScrubKeydown(event: KeyboardEvent): void {
    if (event.key === 'ArrowLeft') { event.preventDefault(); this.setWindowStart(this.windowStart() - HOUR_MS); }
    else if (event.key === 'ArrowRight') { event.preventDefault(); this.setWindowStart(this.windowStart() + HOUR_MS); }
    else if (event.key === 'Home') { event.preventDefault(); this.goNow(); }
    else if (event.key === 'PageUp') { event.preventDefault(); this.stepWindow(-1); }
    else if (event.key === 'PageDown') { event.preventDefault(); this.stepWindow(1); }
  }

  private scrubTimeAt(clientX: number): number {
    const track = this.scrubTrack;
    if (!track) return this.windowStart();
    const rect = track.getBoundingClientRect();
    const ratio = Math.max(0, Math.min(1, (clientX - rect.left) / Math.max(1, rect.width)));
    return this.dayStart() + ratio * DAY_MS;
  }

  onGuidePointerDown(event: PointerEvent): void {
    if (event.button !== 0 || event.pointerType === 'touch') return;
    const target = event.target;
    if (!(target instanceof Element)) return;
    if (target.closest('.tv-guide-variant-trigger, .tv-guide-variant-menu, .tv-guide-channel-main')) return;
    this.guideDragging = true;
    this.guideMoved = false;
    this.guideStartX = event.clientX;
    this.guideStartWindow = this.windowStart();
    this.guidePointerId = event.pointerId;
  }

  @HostListener('document:pointermove', ['$event'])
  onDocumentPointerMove(event: PointerEvent): void {
    if (!this.guideDragging || event.pointerId !== this.guidePointerId) return;
    const dx = event.clientX - this.guideStartX;
    if (!this.guideMoved && Math.abs(dx) < 5) return;
    if (!this.guideMoved) {
      this.guideMoved = true;
      this.guidePanning.set(true);
    }
    const trackWidth = this.axis()?.nativeElement.getBoundingClientRect().width || this.scroller()?.nativeElement.getBoundingClientRect().width || 1;
    const deltaMs = -(dx / Math.max(1, trackWidth)) * WINDOW_MS;
    this.setWindowStart(this.guideStartWindow + deltaMs);
  }

  @HostListener('window:resize')
  onWindowResize(): void {
    this.repositionVariantMenu();
  }

  @HostListener('window:scroll')
  onWindowScroll(): void {
    this.repositionVariantMenu();
  }

  @HostListener('document:pointerup', ['$event'])
  @HostListener('document:pointercancel', ['$event'])
  onDocumentPointerUp(event: PointerEvent): void {
    if (!this.guideDragging || event.pointerId !== this.guidePointerId) return;
    this.guideDragging = false;
    this.guidePanning.set(false);
    this.guidePointerId = null;
    if (this.guideMoved) {
      this.suppressClick = true;
      setTimeout(() => { this.suppressClick = false; }, 80);
    }
    this.guideMoved = false;
  }

  onGuideWheel(event: WheelEvent): void {
    const horizontal = Math.abs(event.deltaX) > Math.abs(event.deltaY);
    if (!event.shiftKey && !horizontal) return;
    event.preventDefault();
    const delta = horizontal ? event.deltaX : event.deltaY;
    this.wheelAccum += delta;
    if (Math.abs(this.wheelAccum) < 32) return;
    const steps = Math.trunc(this.wheelAccum / 32);
    this.wheelAccum -= steps * 32;
    this.setWindowStart(this.windowStart() + steps * 15 * 60 * 1000);
  }

  @HostListener('document:keydown', ['$event'])
  onDocumentKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape') {
      if (this.selectedProgram()) { this.closeProgram(); event.preventDefault(); return; }
      if (this.openVariantsKey()) { this.closeVariants(true); event.preventDefault(); return; }
    }
    if (event.defaultPrevented || this.selectedProgram() || this.openVariantsKey()) return;
    const target = event.target;
    if (target instanceof HTMLElement && (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName))) return;
    if (event.key === 'ArrowLeft') { event.preventDefault(); this.stepWindow(-1); }
    else if (event.key === 'ArrowRight') { event.preventDefault(); this.stepWindow(1); }
  }

  @HostListener('document:click', ['$event'])
  onDocumentClick(event: MouseEvent): void {
    if (!this.openVariantsKey()) return;
    const target = event.target;
    if (target instanceof Element && target.closest('.tv-guide-variant-trigger, .tv-guide-variant-menu')) return;
    this.closeVariants(false);
  }

  variantQuality(row: GuideRow): string {
    return this.host.qualityLabel(row.item);
  }

  variantOptionTitle(item: CatalogItem): string {
    const title = this.host.displayTitle(item.title, 'live');
    return title.replace(/^\s*(?:ES|AV|TV|GO|VO|M\+|MPlus|TF|PRIME|PLAYER|ATRES|4K|8K)\s*:\s*/i, '').trim() || title;
  }

  syncDayOpen(event: Event): void { this.dayOpen.set((event.currentTarget as HTMLDetailsElement).open); }
}

import { Component, ElementRef, Input, effect, signal, viewChild } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import type { CatalogItem } from '../../models';
import type { LibraryComponent } from './library.component';
import { LibraryLiveGuideComponent } from './library-live-guide.component';

const LIVE_QUALITY_TOKEN = '(?:8k|4k|uhd|fhd|full\\s*hd|hd|sd|raw|ᴿᴬᵂ|2160[pi]?|1080[pi]?|720p?|576[pi]?|480p?)';

/** Quita marcas habituales del proveedor sin tocar el título original de búsqueda. */
function cleanLiveChannelTitle(raw: string): string {
  const original = raw.trim();
  if (!original) return 'Canal sin nombre';
  let value = original
    .replace(/^\s*AV\s*[:\-]\s*/i, '')
    .replace(/\s+/g, ' ')
    .trim();
  const trailing = new RegExp(`(?:\\s*[\\-–—|:(\\[]?\\s*${LIVE_QUALITY_TOKEN}\\s*[\\)\\]]?)+\\s*$`, 'i');
  const cleaned = value.replace(trailing, '').replace(/\s*[-–—|]\s*$/, '').replace(/\s+/g, ' ').trim();
  return cleaned || original;
}

@Component({
  selector: 'wtv-library-catalog',
  standalone: true,
  imports: [FormsModule, RouterLink, LibraryLiveGuideComponent],
  templateUrl: './library-catalog.component.html',
  styleUrl: './library-catalog.component.css',
})
export class LibraryCatalogComponent {
  @Input({ required: true }) host!: LibraryComponent;
  readonly filtersOpen = signal(false);
  private readonly sentinel = viewChild<ElementRef<HTMLElement>>('catalogSentinel');

  liveTitle(item: CatalogItem): string {
    return cleanLiveChannelTitle(this.host.displayTitle(item.title, item.kind));
  }

  liveMonogram(item: CatalogItem): string {
    const title = this.liveTitle(item).trim();
    const firstToken = title.split(/\s+/)[0] || '';
    if (/^\d{1,4}\/\d{1,2}$/.test(firstToken)) return firstToken;
    const parts = title.replace(/[^\p{L}\p{N}+]/gu, ' ').trim().split(/\s+/).filter(Boolean);
    if (!parts.length) return 'TV';
    if (parts.length > 1) return `${Array.from(parts[0])[0]}${Array.from(parts[1])[0]}`.toUpperCase();
    return Array.from(parts[0]).slice(0, 3).join('').toUpperCase();
  }

  liveOnAirCount(): number {
    let count = 0;
    for (const item of this.host.visibleCatalogItems()) {
      if (item.kind !== 'live') continue;
      const guide = this.host.liveGuideFor(item);
      if (guide && this.host.liveGuideCurrent(guide)) count++;
    }
    return count;
  }

  constructor() {
    effect(onCleanup => {
      const sentinel = this.sentinel()?.nativeElement;
      if (!sentinel || typeof IntersectionObserver === 'undefined') return;
      const host = this.host;
      if (!host) return;
      // Track list state so the observer re-checks the sentinel after every
      // appended page, retry or filter change while keeping the scroll position.
      host.section();
      host.liveView();
      host.busy();
      host.items();
      host.page();
      host.loadingMore();
      host.loadMoreError();
      host.hasNextCatalogPage();
      const observer = new IntersectionObserver(entries => {
        if (!entries.some(entry => entry.isIntersecting)) return;
        if (host.busy() || host.loadingMore() || host.loadMoreError() || !host.hasNextCatalogPage()) return;
        host.loadMoreCatalog();
      }, { rootMargin: '600px 0px' });
      observer.observe(sentinel);
      onCleanup(() => observer.disconnect());
    });
  }
}

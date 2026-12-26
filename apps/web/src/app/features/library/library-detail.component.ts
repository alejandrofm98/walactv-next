import { Component, Input } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import type { LibraryComponent } from './library.component';

@Component({
  selector: 'wtv-library-detail',
  standalone: true,
  imports: [FormsModule, RouterLink],
  templateUrl: './library-detail.component.html',
  styleUrl: './library-detail.component.css',
})
export class LibraryDetailComponent {
  @Input({ required: true }) host!: LibraryComponent;

  scrollToVersions(): void {
    if (typeof document === 'undefined') return;
    const target = document.getElementById('detail-versions');
    if (!target) return;
    const reduceMotion = typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    target.scrollIntoView({ behavior: reduceMotion ? 'auto' : 'smooth', block: 'start' });
  }
}

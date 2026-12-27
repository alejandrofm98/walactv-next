import { Component, Input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import type { LibraryComponent } from './library.component';
import { LibraryLiveGuideComponent } from './library-live-guide.component';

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
}

import { Component, Input } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { LibraryComponent } from './library.component';

@Component({
  selector: 'wtv-library-favorites',
  standalone: true,
  imports: [FormsModule],
  templateUrl: './library-favorites.component.html',
  styleUrl: './library-favorites.component.css',
})
export class LibraryFavoritesComponent {
  @Input({ required: true }) host!: LibraryComponent;
}

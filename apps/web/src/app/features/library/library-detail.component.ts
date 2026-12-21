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
}

import { Component, Input } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { LibraryComponent } from './library.component';

@Component({
  selector: 'wtv-library-settings',
  standalone: true,
  imports: [FormsModule],
  templateUrl: './library-settings.component.html',
  styleUrl: './library-settings.component.css',
})
export class LibrarySettingsComponent {
  @Input({ required: true }) host!: LibraryComponent;
}

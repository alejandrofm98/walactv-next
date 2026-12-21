import { Component, Input } from '@angular/core';
import type { PlayerComponent } from './player.component';

@Component({
  selector: 'wtv-player-controls',
  standalone: true,
  templateUrl: './player-controls.component.html',
  styleUrl: './player-controls.component.css',
})
export class PlayerControlsComponent {
  @Input({ required: true }) host!: PlayerComponent;
}

import { Component, Input } from '@angular/core';
import { PlayerVolumeComponent } from './player-volume.component';
import type { PlayerComponent } from './player.component';

@Component({
  selector: 'wtv-player-controls',
  standalone: true,
  imports: [PlayerVolumeComponent],
  templateUrl: './player-controls.component.html',
  styleUrl: './player-controls.component.css',
})
export class PlayerControlsComponent {
  @Input({ required: true }) host!: PlayerComponent;
}

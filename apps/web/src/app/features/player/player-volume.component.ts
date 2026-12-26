import { Component, Input } from '@angular/core';
import type { PlayerComponent } from './player.component';

@Component({
  selector: 'wtv-player-volume',
  standalone: true,
  templateUrl: './player-volume.component.html',
  styleUrl: './player-volume.component.css',
})
export class PlayerVolumeComponent {
  @Input({ required: true }) host!: PlayerComponent;
}

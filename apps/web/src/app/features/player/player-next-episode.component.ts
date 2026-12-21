import { Component, Input } from '@angular/core';
import type { PlayerComponent } from './player.component';

@Component({
  selector: 'wtv-player-next-episode',
  standalone: true,
  templateUrl: './player-next-episode.component.html',
  styleUrl: './player-next-episode.component.css',
})
export class PlayerNextEpisodeComponent {
  @Input({ required: true }) host!: PlayerComponent;
}

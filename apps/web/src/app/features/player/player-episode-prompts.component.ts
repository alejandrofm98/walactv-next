import { Component, Input } from '@angular/core';
import type { PlayerComponent } from './player.component';

@Component({
  selector: 'wtv-player-episode-prompts',
  standalone: true,
  templateUrl: './player-episode-prompts.component.html',
  styleUrl: './player-episode-prompts.component.css',
})
export class PlayerEpisodePromptsComponent {
  @Input({ required: true }) host!: PlayerComponent;
}

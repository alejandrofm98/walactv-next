import { Component, Input } from '@angular/core';
import type { PlayerComponent } from './player.component';

@Component({
  selector: 'wtv-player-live-channels',
  standalone: true,
  templateUrl: './player-live-channels.component.html',
  styleUrl: './player-live-channels.component.css',
})
export class PlayerLiveChannelsComponent {
  @Input({ required: true }) host!: PlayerComponent;
}

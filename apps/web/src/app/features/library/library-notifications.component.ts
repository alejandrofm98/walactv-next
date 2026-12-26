import { Component, HostListener, Input, computed, signal } from '@angular/core';
import type { AppNotification } from '../../models';
import type { LibraryComponent } from './library.component';

@Component({
  selector: 'wtv-library-notifications',
  standalone: true,
  templateUrl: './library-notifications.component.html',
  styleUrl: './library-notifications.component.css',
})
export class LibraryNotificationsComponent {
  @Input({ required: true }) host!: LibraryComponent;
  readonly filter = signal<'all' | 'series' | 'event' | 'release'>('all');
  readonly filters: Array<{ id: 'all' | 'series' | 'event' | 'release'; label: string }> = [
    { id: 'all', label: 'Todos' }, { id: 'series', label: 'Series' }, { id: 'event', label: 'Eventos' }, { id: 'release', label: 'Estrenos' },
  ];
  readonly visible = computed(() => this.host.notifications().filter(item => this.filter() === 'all' || item.type === this.filter()));
  readonly groups = computed(() => {
    const items = this.visible();
    const today = new Date().toDateString();
    const weekAgo = Date.now() - 7 * 24 * 60 * 60 * 1000;
    const groups: Array<{ label: string; items: AppNotification[] }> = [
      { label: 'Hoy', items: [] }, { label: 'Esta semana', items: [] }, { label: 'Anteriores', items: [] },
    ];
    for (const item of items) {
      const date = new Date(item.createdAt);
      const index = Number.isNaN(date.getTime()) ? 2 : date.toDateString() === today ? 0 : date.getTime() >= weekAgo ? 1 : 2;
      groups[index].items.push(item);
    }
    return groups.filter(group => group.items.length > 0);
  });

  setFilter(filter: 'all' | 'series' | 'event' | 'release'): void { this.filter.set(filter); }
  typeLabel(type: string): string { return type === 'series' ? 'Serie' : type === 'event' ? 'Evento' : 'Estreno'; }
  iconFor(type: string): string { return type === 'series' ? 'series' : type === 'event' ? 'calendar' : 'star'; }
  timeLabel(value: string): string {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return '';
    return new Intl.DateTimeFormat('es-ES', { day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit' }).format(date);
  }
  openItem(item: AppNotification): void { this.host.openNotification(item); }
  async markAll(): Promise<void> { await this.host.markAllNotificationsRead(); }
  close(): void { this.host.closeNotifications(); }
  trackItem(_: number, item: AppNotification): string { return item.id; }

  @HostListener('document:keydown.escape')
  onEscape(): void { if (this.host.notificationsOpen()) this.close(); }
}

import { Call } from '@wailsio/runtime';

export type Manager = 'mise' | 'npm' | 'pnpm' | 'cargo' | 'dotnet' | 'pipx' | 'uv' | 'bun'
  | 'scoop' | 'winget' | 'choco' | 'brew' | 'port' | 'mas'
  | 'apt' | 'dnf' | 'pacman' | 'snap' | 'flatpak' | 'zypper' | 'apk';
export type Action = 'install' | 'use' | 'update' | 'remove' | 'download' | 'clean';
export interface Task {
  id: number;
  manager: Manager;
  action: Action;
  name: string;
  version: string;
  status: 'queued' | 'running' | 'stopping' | 'cancelled' | 'done' | 'error';
  progress: number;
  output: string;
}
export interface Item {
  name: string;
  version: string;
  path: string;
  active: boolean;
  linked: boolean;
}

const service = 'foundation/internal/shelf.Service';

export async function managers(): Promise<string[]> {
  return (await Call.ByName(`${service}.Managers`)) ?? [];
}

export async function list(manager: Manager): Promise<Item[]> {
  return (await Call.ByName(`${service}.List`, manager)) ?? [];
}

export async function enqueue(manager: Manager, action: Action, name: string, version: string): Promise<number> {
  const id: number = await Call.ByName(`${service}.Enqueue`, manager, action, name, version);
  window.dispatchEvent(new CustomEvent('toolshelf:queued', { detail: id }));
  return id;
}

export async function tasks(): Promise<Task[]> {
  return (await Call.ByName(`${service}.Tasks`)) ?? [];
}

export async function cancelTask(id: number, expectedStatus: 'queued' | 'running'): Promise<void> {
  await Call.ByName(`${service}.Cancel`, id, expectedStatus);
}

export async function downloads(): Promise<string[]> {
  return (await Call.ByName(`${service}.Downloads`)) ?? [];
}

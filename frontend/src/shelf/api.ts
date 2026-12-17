import { Call } from '@wailsio/runtime';

export type Manager = 'mise' | 'npm' | 'pnpm' | 'go' | 'cargo' | 'dotnet' | 'pipx' | 'uv' | 'bun'
  | 'scoop' | 'winget' | 'choco' | 'brew' | 'port' | 'mas'
  | 'apt' | 'dnf' | 'pacman' | 'snap' | 'flatpak' | 'zypper' | 'apk';
export type Action = 'install' | 'use' | 'update' | 'remove' | 'download' | 'clean' | 'share';
export interface Task {
  id: number;
  manager: Manager | 'toolshelf';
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
  command?: string;
  goEnv?: string;
  shared?: boolean;
}

const service = 'foundation/internal/shelf.Service';

export interface AppRelease {
  current: string;
  latest: string;
  available: boolean;
  notes: string;
  size: number;
  asset: string;
}
export function checkAppUpdate(): Promise<AppRelease> {
  return Call.ByName(`${service}.CheckAppUpdate`)
}
export async function queueAppUpdate(tag: string, install: boolean): Promise<number> {
  const id: number = await Call.ByName(`${service}.QueueAppUpdate`, tag, install)
  window.dispatchEvent(new CustomEvent('toolshelf:queued', { detail: id }))
  return id
}

export type ShareRequest = { manager: Manager; name: string; version: string; tool: string; environment: string }
export type SharePlan = { target: string; onPath: boolean; shared: boolean; mise: boolean }
export function previewShare(request: ShareRequest): Promise<SharePlan> {
  return Call.ByName(`${service}.PreviewShare`, { ...request, target: '' })
}
export async function enqueueShare(request: ShareRequest, target: string) {
  const id = await Call.ByName(`${service}.EnqueueShare`, { ...request, target })
  window.dispatchEvent(new CustomEvent('toolshelf:queued', { detail: id }))
}

export async function managers(): Promise<string[]> {
  return (await Call.ByName(`${service}.Managers`)) ?? [];
}

export async function list(manager: Manager): Promise<Item[]> {
  return (await Call.ByName(`${service}.List`, manager)) ?? [];
}

export async function environmentList(manager: Manager, tool: string, version: string): Promise<Item[]> {
  return (await Call.ByName(`${service}.EnvironmentList`, manager, tool, version)) ?? []
}

export type Updates = Record<string, { current: string; latest: string }>
export function updates(manager: Manager): Promise<Updates> {
  return Call.ByName(`${service}.Updates`, manager)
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

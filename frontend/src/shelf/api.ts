import { Call } from '@wailsio/runtime';

export type Manager = 'mise' | 'npm' | 'pnpm' | 'go' | 'cargo' | 'dotnet' | 'pipx' | 'uv' | 'bun'
  | 'scoop' | 'winget' | 'choco' | 'brew' | 'port' | 'mas'
  | 'apt' | 'dnf' | 'pacman' | 'snap' | 'flatpak' | 'zypper' | 'apk';
export type Action = 'install' | 'use' | 'update' | 'remove' | 'download' | 'clean' | 'share' | 'takeover' | 'relocate';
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
  group?: string;
  referenced?: boolean;
  ownerUpdate?: boolean;
  pinned?: boolean;
  version: string;
  path: string;
  active: boolean;
  linked: boolean;
  command?: string;
  goEnv?: string;
  shared?: boolean;
}

const service = 'foundation/internal/shelf.Service';

export type ReleaseMode = 'jar' | 'zip'
export type Adoption = {
  id: string;
  path: string;
  name: string;
  version: string;
  source: string;
  issue: string;
} & ({ manager: Manager; mode: 'native' | 'portable' } | { manager: 'toolshelf'; mode: ReleaseMode })

export type ReleaseRequest = { path: string; repo: string; pattern: string; mode: ReleaseMode }
export interface ReleasePlan extends ReleaseRequest {
  version: string
  assets: {name: string; size: number; digest: string; matched: boolean}[] | null
  selected: string
  warning: string
}
export const previewRelease = ({path, repo, pattern, mode}: ReleaseRequest): Promise<ReleasePlan> =>
  Call.ByName(`${service}.PreviewRelease`, path, repo, pattern, mode)
export const adoptRelease = ({path, repo, pattern, mode}: ReleaseRequest): Promise<Adoption> =>
  Call.ByName(`${service}.AdoptRelease`, path, repo, pattern, mode)

export const pickAdoptionFile = (): Promise<string> => Call.ByName(`${service}.PickAdoptionFile`)
export const adoptions = async (): Promise<Adoption[]> => (await Call.ByName(`${service}.Adoptions`)) ?? []
export const adoptionLatest = (id: string): Promise<string> => Call.ByName(`${service}.AdoptionLatest`, id)
export const releaseAdoption = (id: string): Promise<void> => Call.ByName(`${service}.ReleaseAdoption`, id)
export const adopt = (plan: Adoption): Promise<Adoption> =>
  Call.ByName(`${service}.Adopt`, plan.path, plan.manager, plan.name, plan.mode)
export async function previewAdoption(path: string, name: string): Promise<Adoption[]> {
  if (name) return [await Call.ByName(`${service}.PreviewPortable`, path, name)]
  return (await Call.ByName(`${service}.PreviewAdoption`, path)) ?? []
}
export async function queueAdoption(id: string) {
  const task = await Call.ByName(`${service}.QueueAdoption`, id)
  window.dispatchEvent(new CustomEvent('toolshelf:queued', {detail: task}))
}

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

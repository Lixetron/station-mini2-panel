export interface Device {
  name?: string
  model?: string
  firmware?: string
  ip?: string
  mac?: string
}

export interface Memory {
  total_kb: number
  available_kb: number
  free_kb?: number
  cached_kb?: number
  buffers_kb?: number
  swap_total_kb?: number
  swap_free_kb?: number
}

export interface Disk {
  mount: string
  total_kb: number
  used_kb?: number
  avail_kb: number
}

export interface Audio {
  volume: number
  volume_max?: number
  muted?: boolean
  player?: string
  state?: string
  player_volume?: number
}

export interface Music {
  source: string
  state: string
  title?: string
  artist?: string
  album?: string
  cover_url?: string
}

export interface Service {
  name: string
  label?: string
  active: boolean
  rss_kb?: number
}

export interface Process {
  name: string
  rss_kb: number
}

export interface Network {
  ssid?: string
  rssi_dbm?: number
}

export interface Snapshot {
  version?: number
  ts?: number
  device: Device
  uptime_s?: number
  load1?: number
  load5?: number
  load15?: number
  memory?: Memory
  disks?: Disk[]
  temperature_c?: number
  audio?: Audio
  music?: Music
  services?: Service[]
  processes?: Process[]
  network?: Network
}

export interface Point {
  t: number
  mem_avail_kb?: number
  mem_total_kb?: number
  temp_c?: number
  volume?: number
  disk_avail_kb?: number
  disk_total_kb?: number
  load1?: number
}

export interface State {
  now: number
  online: boolean
  last_seen?: number
  snapshot: Snapshot | null
  point?: Point
}

export interface HistoryResponse {
  now: number
  points: Point[]
}

export interface Health {
  status: string
  demo: boolean
  version: string
}

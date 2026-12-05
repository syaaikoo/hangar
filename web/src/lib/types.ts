export interface User {
  id: string;
  username: string;
  role: "admin" | "user";
  created_at: string;
}

export interface DockerStatus {
  connected: boolean;
  version: string;
  api_version: string;
  host: string;
  containers: number;
  containers_running: number;
  error?: string;
}

export interface Health {
  status: string;
  version: string;
  needs_setup: boolean;
  data_dir?: string;
  docker: DockerStatus;
}

export interface TemplatePort {
  container: number;
  protocol: string;
}

export interface Template {
  id: string;
  name: string;
  description: string;
  category: string;
  image: string;
  port: TemplatePort;
  cpu: number;
  memory_mb: number;
  pids_limit: number;
  env: Record<string, string>;
  command: string[] | null;
  mount_path: string;
  tty: boolean;
  user: string;
  read_only: boolean;
}

export interface Server {
  id: string;
  name: string;
  template_id: string;
  template_name: string;
  image: string;
  container_id: string;
  port: number;
  cpu: number;
  memory_mb: number;
  pids_limit: number;
  mount_path: string;
  tty: boolean;
  status: string;
  node: string;
  created_at: string;
  updated_at: string;
  env: Record<string, string>;
  volume_path: string;
  protocol: string;
  read_only: boolean;
  usage?: Stats;
}

export interface HostResources {
  cpu_count: number;
  cpu_percent: number;
  mem_total: number;
  mem_used: number;
  mem_available: number;
  disk_total: number;
  disk_used: number;
  disk_free: number;
  updated_at: string;
}

export interface HostResourcesResponse {
  host: HostResources;
  allocated_cpu: number;
  allocated_mem_mb: number;
  free_cpu: number;
  free_mem_mb: number;
  docker: DockerStatus;
}

export interface Backup {
  id: string;
  server_id: string;
  name: string;
  path: string;
  size: number;
  created_at: string;
}

export interface Activity {
  id: number;
  user_id: string;
  username: string;
  action: string;
  detail: string;
  created_at: string;
}

export interface FileEntry {
  name: string;
  path: string;
  is_dir: boolean;
  size: number;
  mod_time: string;
}

export interface Stats {
  cpu_percent: number;
  mem_used: number;
  mem_limit: number;
  net_rx: number;
  net_tx: number;
  pids: number;
}

export interface Dashboard {
  servers_total: number;
  servers_running: number;
  servers_stopped: number;
  players_online: number;
  nodes_online: number;
  host: HostResources;
  docker: DockerStatus;
  allocated_cpu: number;
  allocated_mem_mb: number;
  recent_activity: Activity[];
}

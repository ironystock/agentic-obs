export interface OBSStatus {
  instance: string;
  state: string;
  connected: boolean;
  obs_version?: string;
  websocket_version?: string;
  platform?: string;
  current_scene?: string;
  preview_scene?: string;
  studio_mode: boolean;
  recording: boolean;
  recording_paused: boolean;
  recording_timecode?: string;
  streaming: boolean;
  streaming_timecode?: string;
  virtual_cam: boolean;
  replay_buffer: boolean;
  fps: number;
  frame_time_ms: number;
  cpu_usage: number;
  memory_mb: number;
  render_skipped_frames: number;
  output_skipped_frames: number;
}

export interface SceneItem {
  name: string;
  is_program: boolean;
  is_preview: boolean;
  thumbnail_url?: string;
}

export interface AudioChannel {
  name: string;
  input_kind: string;
  volume_mul: number;
  volume_db: number;
  volume_percent: number;
  muted: boolean;
  monitor_type?: string;
}

export interface AutomationRule {
  id: number;
  instance: string;
  name: string;
  description?: string;
  enabled: boolean;
  trigger_type: string;
  run_count: number;
  last_run?: string;
}

export interface RuleExecution {
  id: number;
  rule_name: string;
  instance: string;
  trigger_type: string;
  status: string;
  duration_ms: number;
  started_at: string;
  error?: string;
}

export interface ScreenshotSource {
  id: number;
  instance: string;
  name: string;
  source_name: string;
  cadence_ms: number;
  image_format: string;
  enabled: boolean;
  url: string;
}

export interface ActionRecord {
  id: number;
  instance: string;
  action: string;
  tool_name: string;
  success: boolean;
  duration_ms: number;
  created_at: string;
}

export interface StudioOverview {
  version: string;
  uptime: string;
  default_instance: string;
  instances: OBSStatus[];
  mcp_endpoint: string;
  server_card_url: string;
}

export interface DocMeta {
  name: string;
  title: string;
  description: string;
}

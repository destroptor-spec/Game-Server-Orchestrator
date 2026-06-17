CREATE TABLE IF NOT EXISTS schema_migrations (
  version text PRIMARY KEY,
  applied_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS users (
  id text PRIMARY KEY,
  name text NOT NULL,
  email text NOT NULL UNIQUE,
  role text NOT NULL CHECK (role IN ('admin', 'operator', 'viewer')),
  password_hash text NOT NULL,
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
  token text PRIMARY KEY,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  csrf_token text NOT NULL,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS hosts (
  id text PRIMARY KEY,
  name text NOT NULL,
  address text NOT NULL,
  ssh_port integer NOT NULL DEFAULT 22,
  username text NOT NULL,
  access_mode text NOT NULL,
  credential_ref text,
  labels jsonb NOT NULL DEFAULT '{}'::jsonb,
  health text NOT NULL,
  os text,
  kernel text,
  disk_free_gb integer NOT NULL DEFAULT 0,
  cpu_percent integer NOT NULL DEFAULT 0,
  memory_percent integer NOT NULL DEFAULT 0,
  last_checked_at timestamptz,
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS games (
  id text PRIMARY KEY,
  name text NOT NULL,
  script_name text NOT NULL,
  steam_app_id text,
  default_port integer NOT NULL DEFAULT 0,
  tags jsonb NOT NULL DEFAULT '[]'::jsonb
);

CREATE TABLE IF NOT EXISTS instances (
  id text PRIMARY KEY,
  host_id text NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
  name text NOT NULL,
  game_id text NOT NULL REFERENCES games(id),
  linux_user text NOT NULL,
  install_path text NOT NULL,
  script_name text NOT NULL,
  config_path text NOT NULL,
  status text NOT NULL,
  ports jsonb NOT NULL DEFAULT '[]'::jsonb,
  allowed_roots jsonb NOT NULL DEFAULT '[]'::jsonb,
  players jsonb NOT NULL DEFAULT '{}'::jsonb,
  maintenance jsonb NOT NULL DEFAULT '{}'::jsonb,
  config_snapshot jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  UNIQUE (host_id, linux_user, script_name)
);

CREATE TABLE IF NOT EXISTS jobs (
  id text PRIMARY KEY,
  type text NOT NULL,
  status text NOT NULL,
  host_id text REFERENCES hosts(id) ON DELETE SET NULL,
  instance_id text REFERENCES instances(id) ON DELETE SET NULL,
  actor_id text REFERENCES users(id) ON DELETE SET NULL,
  command text,
  dangerous boolean NOT NULL DEFAULT false,
  confirmed boolean NOT NULL DEFAULT false,
  exit_code integer,
  started_at timestamptz,
  completed_at timestamptz,
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  logs jsonb NOT NULL DEFAULT '[]'::jsonb
);

CREATE TABLE IF NOT EXISTS schedules (
  id text PRIMARY KEY,
  name text NOT NULL,
  action text NOT NULL,
  instance_id text REFERENCES instances(id) ON DELETE CASCADE,
  host_id text REFERENCES hosts(id) ON DELETE CASCADE,
  cron text NOT NULL,
  timezone text NOT NULL,
  enabled boolean NOT NULL DEFAULT true,
  last_run_at timestamptz,
  next_run_at timestamptz,
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS updates (
  id text PRIMARY KEY,
  instance_id text NOT NULL REFERENCES instances(id) ON DELETE CASCADE,
  game_version text,
  lgsm_version text,
  status text NOT NULL,
  detected_at timestamptz NOT NULL,
  approved_at timestamptz,
  deferred_to timestamptz,
  applied_at timestamptz
);

CREATE TABLE IF NOT EXISTS backups (
  id text PRIMARY KEY,
  instance_id text NOT NULL REFERENCES instances(id) ON DELETE CASCADE,
  path text NOT NULL,
  size_bytes bigint NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS notification_channels (
  id text PRIMARY KEY,
  name text NOT NULL,
  type text NOT NULL,
  enabled boolean NOT NULL DEFAULT true,
  severity text NOT NULL,
  filters jsonb NOT NULL DEFAULT '{}'::jsonb,
  encrypted_secret_ref text,
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS notifications (
  id text PRIMARY KEY,
  type text NOT NULL,
  severity text NOT NULL,
  title text NOT NULL,
  body text NOT NULL,
  host_id text REFERENCES hosts(id) ON DELETE SET NULL,
  instance_id text REFERENCES instances(id) ON DELETE SET NULL,
  read boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS notification_deliveries (
  id text PRIMARY KEY,
  notification_id text NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
  channel_id text NOT NULL REFERENCES notification_channels(id) ON DELETE CASCADE,
  status text NOT NULL,
  attempts integer NOT NULL DEFAULT 0,
  redacted_payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  last_error text,
  delivered_at timestamptz,
  created_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_events (
  id text PRIMARY KEY,
  actor_id text REFERENCES users(id) ON DELETE SET NULL,
  action text NOT NULL,
  target_type text NOT NULL,
  target_id text,
  ip text,
  metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS app_state (
  id text PRIMARY KEY,
  payload jsonb NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions (expires_at);
CREATE INDEX IF NOT EXISTS idx_hosts_health ON hosts (health);
CREATE INDEX IF NOT EXISTS idx_instances_host_id ON instances (host_id);
CREATE INDEX IF NOT EXISTS idx_instances_status ON instances (status);
CREATE INDEX IF NOT EXISTS idx_jobs_status_created_at ON jobs (status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_jobs_instance_id ON jobs (instance_id);
CREATE INDEX IF NOT EXISTS idx_schedules_enabled ON schedules (enabled);
CREATE INDEX IF NOT EXISTS idx_updates_status_detected_at ON updates (status, detected_at DESC);
CREATE INDEX IF NOT EXISTS idx_notifications_read_created_at ON notifications (read, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_created_at ON audit_events (created_at DESC);

INSERT INTO games (id, name, script_name, steam_app_id, default_port, tags)
VALUES
  ('cs2', 'Counter-Strike 2', 'cs2server', '730', 27015, '["steamcmd", "source2"]'::jsonb),
  ('rust', 'Rust', 'rustserver', '258550', 28015, '["steamcmd", "survival"]'::jsonb),
  ('gmod', 'Garry''s Mod', 'gmodserver', '4020', 27015, '["steamcmd", "source"]'::jsonb),
  ('valheim', 'Valheim', 'vhserver', '896660', 2456, '["steamcmd", "survival"]'::jsonb)
ON CONFLICT (id) DO UPDATE
SET name = EXCLUDED.name,
    script_name = EXCLUDED.script_name,
    steam_app_id = EXCLUDED.steam_app_id,
    default_port = EXCLUDED.default_port,
    tags = EXCLUDED.tags;

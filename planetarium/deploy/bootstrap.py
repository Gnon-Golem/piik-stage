"""Provision the independent SyncTV database on the existing PostgreSQL 16 host."""
import os
import secrets
import subprocess
from pathlib import Path

os.umask(0o077)
conf = Path('/etc/planetarium')
conf.mkdir(exist_ok=True)
env = conf / 'synctv.env'
psql = ['runuser', '-u', 'postgres', '--', 'psql', '-X', '-v', 'ON_ERROR_STOP=1']

def query(sql):
    return subprocess.check_output(psql + ['-Atc', sql], cwd='/tmp', text=True).strip()

if not env.exists():
    if query("SELECT 1 FROM pg_roles WHERE rolname='planetarium'") or query("SELECT 1 FROM pg_database WHERE datname='planetarium'"):
        raise RuntimeError('Recover the existing planetarium configuration and database before provisioning.')
    admin = secrets.token_urlsafe(27)
    password = secrets.token_hex(24)
    settings = {
        'SYNCTV_DATABASE_URL': f'postgresql://planetarium:{password}@localhost/planetarium?host=/var/run/postgresql',
        'SYNCTV_BOOTSTRAP_ROOT_USERNAME': 'root',
        'SYNCTV_BOOTSTRAP_ROOT_PASSWORD': admin,
        'SYNCTV_BOOTSTRAP_CREATE_ROOT_USER': 'true',
        'SYNCTV_DATA_DIR': '/data', 'SYNCTV_REDIS_URL': '', 'SYNCTV_CLUSTER_ENABLED': 'false',
        'SYNCTV_SECURITY_SSRF_ENABLED': 'true', 'SYNCTV_SECURITY_SSRF_ALLOW_PRIVATE_NETWORK_TARGETS': 'false',
        'SYNCTV_SERVER_TRUSTED_PROXIES': '10.88.0.1', 'SYNCTV_HEALTH_HOST': '127.0.0.1',
        'SYNCTV_DATABASE_MIN_CONNECTIONS': '1', 'SYNCTV_DATABASE_MAX_CONNECTIONS': '10',
        'SYNCTV_PROXY_SLICE_CACHE_MAX_CACHE_SIZE_BYTES': '33554432', 'SYNCTV_TIME_TIMEZONE': 'Asia/Shanghai',
        'SYNCTV_WEBRTC_ENABLE_BUILTIN_STUN': 'false',
    }
    for key in ('JWT_SECRET', 'CLUSTER_SECRET', 'FILE_UPLOAD_TOKEN_SECRET', 'SECURITY_CREDENTIAL_ENCRYPTION_KEY',
                'SECURITY_TOTP_ENCRYPTION_KEY', 'SECURITY_EMAIL_OUTBOX_ENCRYPTION_KEY', 'SECURITY_OPAQUE_SERVER_SETUP_SECRET',
                'SECURITY_PROXY_SIGNING_KEY', 'SECURITY_MEDIA_SWARM_SIGNING_KEY', 'SECURITY_PROVIDER_SESSION_ENCRYPTION_KEY',
                'SECURITY_LOGIN_DISCOVERY_KEY', 'SECURITY_WEBAUTHN_ENUMERATION_KEY'):
        settings['SYNCTV_' + key] = secrets.token_hex(32)
    (conf / 'admin-password').write_text(admin + '\n')
    pending = conf / 'synctv.env.pending'
    pending.write_text(''.join(f'{k}={v}\n' for k, v in settings.items()))
    sql = f"CREATE ROLE planetarium LOGIN PASSWORD '{password}';\nCREATE DATABASE planetarium OWNER planetarium;"
    subprocess.run(psql, input=sql, text=True, check=True, cwd='/tmp')
    pending.replace(env)

data = Path('/var/lib/planetarium/synctv')
data.mkdir(parents=True, exist_ok=True)
os.chown(data, 1000, 1000)
hba = Path('/etc/postgresql/16/main/pg_hba.conf')
line = 'local planetarium planetarium scram-sha-256\n'
if line not in hba.read_text().splitlines(keepends=True):
    backup = conf / 'pg_hba.before'
    if not backup.exists():
        backup.write_bytes(hba.read_bytes())
    hba.write_text(line + hba.read_text())
    subprocess.run(['pg_ctlcluster', '16', 'main', 'reload'], check=True)

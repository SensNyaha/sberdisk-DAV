#!/bin/sh
set -eu

armed=/run/sberdav-v1-rollout.armed
unit_backup=/var/lib/sberdav-maintenance/sberdav-mount.service-pre-v1-20261216
config_backup=/var/lib/sberdav-maintenance/rclone.conf-pre-v1-20261216
unit_target=/etc/systemd/system/sberdav-mount.service
config_target=/etc/sberdav/rclone.conf
unit_sha=92d547933ca663fdd652170f58ce2f6bc8d7bc95fc170a2a0aad6c64bf8e6197
config_sha=283bcccc89d8df9f9c94a3f48a1ad675f6bc65afd52c4829b0430b026b138532
old_rclone=/opt/sberdav/releases/d4a45c9/bin/rclone
old_plugins=/opt/sberdav/releases/d4a45c9/plugins-ro

fail() {
    printf '%s\n' "sberdav_v1_rollback=failed reason=$1" >&2
    exit 1
}

hash_is() {
    [ -f "$1" ] && [ ! -L "$1" ] || return 1
    [ "$(stat -c '%u:%a' -- "$1")" = '0:600' ] || return 1
    [ "$(sha256sum -- "$1" | cut -d ' ' -f 1)" = "$2" ]
}

[ "$(id -u)" = 0 ] || fail not-root
[ -e "$armed" ] || { printf '%s\n' 'sberdav_v1_rollback=not-armed'; exit 0; }
[ -f "$armed" ] && [ ! -L "$armed" ] || fail marker-invalid
[ "$(stat -c '%u:%a' -- "$armed")" = '0:600' ] || fail marker-permissions
[ ! -L "$unit_target" ] || fail unit-target-symlink
[ ! -L "$config_target" ] || fail config-target-symlink
hash_is "$unit_backup" "$unit_sha" || fail unit-backup-mismatch
hash_is "$config_backup" "$config_sha" || fail config-backup-mismatch

systemctl stop sberdav-mount.path >/dev/null 2>&1 || true
systemctl disable sberdav-mount.path >/dev/null 2>&1 || true
systemctl stop sberdav-mount.service >/dev/null 2>&1 || true
install -o root -g root -m 0644 -- "$unit_backup" "$unit_target"
install -o root -g sberdav -m 0640 -- "$config_backup" "$config_target"
[ "$(sha256sum -- "$unit_target" | cut -d ' ' -f 1)" = "$unit_sha" ] || fail unit-restore-mismatch
[ "$(sha256sum -- "$config_target" | cut -d ' ' -f 1)" = "$config_sha" ] || fail config-restore-mismatch
systemctl daemon-reload
systemctl enable sberdav-mount.service >/dev/null
systemctl start sberdav-mount.service

mounted=0
for _ in $(seq 1 90); do
    info=$(findmnt -rn -T /mnt/sberdisk -o FSTYPE,OPTIONS 2>/dev/null || true)
    fstype=${info%% *}
    options=${info#* }
    if [ "$fstype" = fuse.rclone ] && [ "$options" != "$info" ]; then
        case ",$options," in
            *,ro,*) mounted=1; break ;;
        esac
    fi
    sleep 1
done
[ "$mounted" = 1 ] || fail restored-mount-not-read-only
systemctl is-active --quiet sberdav-mount.service || fail restored-service-inactive

if ! timeout --signal=TERM 45s runuser -u sberdav -- env \
    HOME=/var/lib/sberdav \
    RCLONE_PLUGIN_PATH="$old_plugins" \
    "$old_rclone" --config="$config_target" lsf sber: >/dev/null 2>&1; then
    fail restored-api-list-failed
fi

rm -f -- "$armed"
systemctl stop sberdav-v1-rollback.timer >/dev/null 2>&1 || true
printf '%s\n' 'sberdav_v1_rollback=restored api-list=pass mount=read-only'

"""Classify Linux mountpoint results without accepting infrastructure errors.

GNU util-linux mountpoint returns 0 for a mount, 32 for an existing
non-mountpoint, and 1 when the path is missing or an error occurs.
Accept exit 1 only after an independent path-absence check.
"""


def confirmed_unmounted(mountpoint_exit: int, missing_path_exit: int | None = None) -> bool:
    """Return True only for a definite non-mountpoint or absent directory.

    missing_path_exit is the exit status of 'test ! -e MOUNT_PATH' inside
    the same still-running container. Status 0 means absent, 1 means
    present; any other value cannot establish absence. Retain both codes.
    """
    if mountpoint_exit == 32:
        return True
    if mountpoint_exit == 1 and missing_path_exit == 0:
        return True
    return False

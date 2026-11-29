"""Bind terminal systemd evidence to one exact invocation, even after unload.

Pure verifier: no network, subprocess, writes, or service control.
"""
import json
import re

STARTED = "39f53479d3a045ac8e11786248231fbf"
DEACTIVATED = "7ad2d189f7e94e70a38c781354912448"
UNIT_NAME = re.compile(r"sberdav-[a-zA-Z0-9_-]+\.service")
INVOCATION = re.compile(r"[0-9a-f]{32}")


def require(ok, message):
    if not ok:
        raise ValueError(message)


def verify_terminal_unit(state, raw, unit, invocation, controller=None, *,
                         require_controller=True):
    require(UNIT_NAME.fullmatch(unit) and INVOCATION.fullmatch(invocation),
            "invalid unit/invocation")
    require(state["MainPID"] == "0" and state["NRestarts"] == "0"
            and state["ActiveState"] in ("inactive", "failed")
            and state["LoadState"] in ("loaded", "not-found")
            and (state["InvocationID"] == invocation or
                 (state["LoadState"] == "not-found" and state["ActiveState"] == "inactive"
                  and state["InvocationID"] == "")), "unit not terminal or identity differs")
    require(0 < len(raw) <= 16 << 20, "journal missing or oversized")
    rows = [json.loads(line) for line in raw.splitlines() if line.strip()]
    managed = [(i, r) for i, r in enumerate(rows) if r.get("UNIT") == unit]
    actor = [(i, r) for i, r in enumerate(rows) if r.get("_SYSTEMD_UNIT") == unit]
    require(managed and actor and all(
        r.get("_PID") == "1" and r.get("_SYSTEMD_UNIT") == "init.scope"
        and r.get("INVOCATION_ID") == invocation for _, r in managed)
        and all(r.get("_SYSTEMD_INVOCATION_ID") == invocation for _, r in actor),
        "journal includes another invocation or untrusted manager")
    boots = {r.get("_BOOT_ID") for _, r in managed+actor}
    require(len(boots) == 1 and all(isinstance(b,str) and INVOCATION.fullmatch(b) for b in boots),
            "journal crosses boot identity")
    starts = [i for i,r in managed if r.get("MESSAGE_ID") == STARTED
              and isinstance(r.get("MESSAGE"),str)
              and r["MESSAGE"].startswith("Started "+unit)]
    successes = [i for i,r in managed if r.get("MESSAGE_ID") == DEACTIVATED
                 and r.get("MESSAGE") == unit+": Deactivated successfully."]
    failures = [i for i,r in managed if isinstance(r.get("MESSAGE"),str)
                and r["MESSAGE"].startswith(unit+": Failed with result ")]
    require(len(starts) == 1, "journal does not prove one start")
    success = (state["ActiveState"] == "inactive" and state["Result"] == "success"
               and state["ExecMainStatus"] == "0" and len(successes) == 1
               and not failures)
    if success:
        terminal = successes[0]
    else:
        require(state["ActiveState"] == "failed" and state["LoadState"] == "loaded"
                and state["Result"] != "success" and state["InvocationID"] == invocation
                and len(failures) == 1 and not successes, "journal terminal result ambiguous")
        terminal = failures[0]
    require(all(starts[0] < i < terminal for i,_ in actor), "actor records outside lifecycle")
    bound = False
    if controller is not None:
        candidates = []
        for i,r in actor:
            msg = r.get("MESSAGE")
            if not isinstance(msg,str) or not msg.startswith("{"):
                continue
            try:
                value = json.loads(msg)
            except ValueError:
                continue
            if isinstance(value,dict) and "action_sha256" in value and "pass_result" in value:
                candidates.append(value)
        require(candidates == [controller], "controller file is not the unique journal report")
        bound = True
    require(not (success and require_controller) or bound,
            "successful unit lacks exact controller journal proof")
    return {"unit":unit, "invocation":invocation, "success":success,
            "controller_bound":bound, "start_records":1, "terminal_records":1}

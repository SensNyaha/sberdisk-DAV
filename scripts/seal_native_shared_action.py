"""Seal the reviewed 608 MiB plan with the two reports from one VPS preflight."""

import argparse
from pathlib import Path

from audit_native_one_owner_lifecycle import verify_quota_preflight_reservation
from audit_native_shared_staging import (
    PREFLIGHT_ATTEMPT, QUOTA_HANDOFF_CONTROLLERS, QUOTA_WINDOW_CONTROLLER, read_admission_receipt,
    read_sealed_report, verify_provider_preflight, verify_quota_handoff,
)
from collect_native_one_owner_lifecycle import json_bytes, require, sha, write_new


def seal(review_path, attempt, *, review_sha, receipt_sha,
         predecessor_unit, predecessor_invocation, predecessor_action_sha):
    review = read_sealed_report(review_path, review_sha)
    require(review["prepared_only"] is True and review["preflight_pending"] is True
            and review["dispatch_authorized"] is False
            and review["controller_sha256"] in QUOTA_HANDOFF_CONTROLLERS
            and not {"preflight_sha256", "quota_handoff_sha256", "quota_admission_sha256"} & review.keys(),
            "expected the pinned prepared-only bundle")
    require(attempt.is_dir() and not attempt.is_symlink()
            and PREFLIGHT_ATTEMPT.fullmatch(attempt.name),
            "expected one native preflight attempt directory")
    exit_path = attempt / "exit"
    require(exit_path.is_file() and not exit_path.is_symlink()
            and exit_path.read_bytes() == b"0\n", "native preflight did not finish successfully")
    strict = review.get("quota_window_required", False)
    if review["controller_sha256"] == QUOTA_WINDOW_CONTROLLER:
        require(strict is True, "reviewed two-client actor requires the complete quota window")
    receipt = read_admission_receipt(attempt / "receipt.json", receipt_sha, strict)
    require(receipt["attempt"] == attempt.name, "quota admission receipt is from another attempt")
    if strict:
        verify_quota_preflight_reservation(attempt / "prepaid.json", review["scope"], receipt["prepaid_sha256"])
    handoff = verify_quota_handoff(attempt / "handoff.json", receipt["handoff_sha256"])
    require((handoff["unit"], handoff["invocation"], handoff["action_sha256"]) ==
            (predecessor_unit, predecessor_invocation, predecessor_action_sha),
            "preflight handoff is for another predecessor")
    action = {key: value for key, value in review.items()
              if key not in ("prepared_only", "preflight_pending", "dispatch_authorized")}
    action.update(preflight_sha256=receipt["preflight_sha256"],
                  quota_handoff_sha256=receipt["handoff_sha256"], quota_admission_sha256=receipt_sha)
    verify_provider_preflight(attempt / "provider-preflight.json", action, handoff)
    return action


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for argument in ("review", "attempt", "output"):
        parser.add_argument("--" + argument, required=True, type=Path)
    for argument in ("review-sha", "receipt-sha", "predecessor-unit",
                     "predecessor-invocation", "predecessor-action-sha"):
        parser.add_argument("--" + argument, required=True)
    args = vars(parser.parse_args())
    output = args.pop("output")
    review, attempt = args.pop("review"), args.pop("attempt")
    try:
        action = seal(review, attempt, **args)
        write_new(output, json_bytes(action))
    except (OSError, KeyError, TypeError, ValueError) as error:
        parser.exit(1, f"SHARED_STAGING_ACTION_REFUSED: {error}\n")
    print(sha(output))


if __name__ == "__main__":
    main()

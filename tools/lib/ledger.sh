# lib/ledger.sh — versioning-ledger completion hook (env-gated, never fatal).
# Sourced via tools/lib.sh; never sourced or run alone.
#
# Contract (docs/ai/contracts/tools.md, docs/planning/system-projects/orchestration.md):
# phase-execution verbs (build, deploy, e2e) POST the deployment-repo HEAD
# sha to $LEDGER_API_URL when set. The URL is the full phase-complete
# (or close) endpoint for the phase being executed, e.g.
# http://localhost:8181/gongsho/versioning/ledger/ledgers/<id>/phases/<seq>/complete
# (the ledger id and phase ride in the URL path; the body carries only
# the commit hash). When LEDGER_API_URL is unset or empty, this is a
# silent no-op: zero calls, zero behavior change (no curl, no log,
# exit 0). When set, failures never fail the verb (log and return 0).

ledger_notify() { # <id> [phase] — POST HEAD sha; always exits 0
    _M_id=${1:-}
    _M_phase=${2:-$VERB}
    [ -n "$_M_id" ] || return 0
    [ -n "${LEDGER_API_URL:-}" ] || return 0
    _M_app=$(app_dir "$_M_id" 2>/dev/null || true)
    _M_sha="unknown"
    if [ -n "$_M_app" ] && command -v git >/dev/null 2>&1; then
        _M_try=$(git -C "$_M_app" rev-parse HEAD 2>/dev/null || true)
        case $_M_try in
            [0-9a-f]*)
                _M_sha=$_M_try ;;
        esac
        unset _M_try
    fi
    # Shas are hex by construction; no jq dep needed.
    _M_body=$(printf '{"commit":"%s"}' "$_M_sha")
    if command -v curl >/dev/null 2>&1; then
        if curl -sS --max-time 5 -X POST -H 'Content-Type: application/json' \
            -d "$_M_body" "$LEDGER_API_URL" >/dev/null 2>&1; then
            log "notified ledger API ($LEDGER_API_URL) for '$_M_id' phase '$_M_phase'"
        else
            log "ledger notify failed (non-fatal; API $LEDGER_API_URL unreachable)"
        fi
    else
        log "ledger notify skipped (non-fatal; missing curl)"
    fi
    unset _M_id _M_phase _M_app _M_sha _M_body
    return 0
}

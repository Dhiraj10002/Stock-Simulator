# Email OTP authentication — implementation checklist

Approved scope: email verification on signup, email OTP password recovery, password strength feedback, minimum 8 characters, zero additional paid services within free-tier limits.

## Status

The OTP package and Brevo HTTPS sender are groundwork only. Signup now accepts eight characters on this branch and has a preliminary local length/pattern strength meter; zxcvbn-ts and backend denylist are still pending. Signup is now wired to feature-flagged draft routes; recovery is not wired. No production routes have been changed. Do not deploy this branch as a completed auth upgrade.

## Setup (no paid services)
- Create a Brevo Free account (300 emails/day), authenticate stock-simulator.in in DNS and verify noreply@stock-simulator.in.
- Keep BREVO_API_KEY, EMAIL_FROM_ADDRESS, EMAIL_FROM_NAME and an independent OTP_SECRET (openssl rand -hex 32) server-side. Never commit actual secrets.
- Reuse the existing Redis container and PostgreSQL. Configure a daily application cap of 280 emails, including a signup cap of 220; the remaining capacity is reserved for recovery. All other email senders must share the budget if added.
- Redis challenge service fails closed. No plaintext OTP is stored; HMAC binds code, purpose, address and challenge. Five-minute TTL, five attempts, 60-second resend cooldown, five sends per email/hour and 20 per IP/hour. Uses a single Redis instance; not Redis Cluster compatible without key design changes.
- Eight characters is the requested minimum, not a recommended password-only security standard. Encourage 15+ and reject common passwords. Keep the existing bcrypt byte limit until an explicit hash migration.

## Remaining integration before merge
1. Add opt-in configuration, inject one shared Redis client and the Brevo sender; refuse production signup if OTP configuration is unavailable. Never silently fall back to unverified signup.
2. Normalize email for new accounts; resolve existing case-collision records before changing lookup/uniqueness. Do not automatically treat legacy unverified emails as trusted password-recovery factors.
3. Signup: validate and hash password before storing pending data; bind the challenge to server-owned pending data. Return opaque challenge ID, not OTP. Verify then transactionally create user, verified-email timestamp, wallet and ledger exactly once. Handle concurrency and retries safely; no account on wrong or expired OTP. Resend retains pending data, replaces old challenge, and does not permit arbitrary data substitution.
4. Recovery: return the same public response for registered and unknown email, with comparable timing; use dummy challenges where necessary. Limit verification attempts for all callers and cap sends. Only eligible verified emails may recover. Verify OTP then issue a short-lived, single-use high-entropy reset grant bound to user and purpose. Atomically update password and revoke refresh sessions. Reject old access tokens using password/token version or session revocation (current access tokens last six hours); serialize concurrent refresh/login/reset. Send confirmation subject to shared quota.
5. Add POST /auth/verify-email, /auth/resend-otp, /auth/forgot-password, /auth/verify-reset-otp, /auth/reset-password. Update Next.js gateway and sessionFetch public endpoint handling; preserve origin checks and cookie protections.
6. Update signup and reset forms with eight-character minimum, confirmation where applicable, keyboard-accessible OTP, resend countdown, and password strength meter. Integrate zxcvbn-ts locally and commit the generated lockfile. Validate independently on backend; reject weak/common passwords using a local denylist. Keep current styling and login compatibility.
7. Test Redis atomicity, concurrent verification, resend, purpose isolation, exhausted quotas, expiry, Brevo errors, unknown-email enumeration, existing users, wallet idempotency, token revocation, CSRF, and full browser flows. Run Go tests, frontend tests/build and CI before review. Do not merge until tests and actual sender/DNS setup are verified.

## Signup integration (draft, not deployed)
- New optional backend-only Compose env file: AUTH_ENV_FILE. On Oracle use the staged /home/ubuntu/.config/stocksim/auth.env via explicit environment variable at deployment; never put credentials in the common .env. Add EMAIL_OTP_ENABLED=true only after complete review and testing. No flag is enabled by this commit.
- When enabled, register returns HTTP 202 and a challenge ID. The signup form verifies the code at /auth/verify-email; resend reuses the original form details through /auth/resend-otp. Account/wallet are created only after verified code, then normal login is attempted. Legacy accounts are not assumed verified. Schema migration adds nullable email_verified_at. A failed DB write after consumption requires requesting a new OTP.
- Remaining: password reset, recovery for existing accounts, session revocation, stronger password validation, Redis integration tests, gateway and browser tests, actual container egress, CI and safe rollout. Existing signup email duplication error still needs enumeration/timing review. Existing flags intentionally retain legacy behavior when off; enabling before both frontend/backend are deployed is unsupported. Do not merge or deploy yet.

## Password recovery and invalidation (draft)
- POST /auth/forgot-password returns a generic 202 and challenge ID for verified, unverified and unknown addresses; ineligible accounts have dummy challenges with the same Redis limits, no email. A 1.5s response floor mitigates obvious timing differences but slow provider responses can still leak timing. No recovery for unverified legacy accounts; existing logins remain supported. Enrollment must be completed before rollout for existing users.
- POST /auth/verify-reset-otp consumes the code and returns a 256-bit random single-use reset grant (Redis HMAC-keyed, five-minute TTL). POST /auth/reset-password checks the eight-character minimum and local denylist, consumes the grant, changes bcrypt hash, increments auth_version, revokes refresh sessions and clears retry payloads in one DB transaction. Login and refresh serialize on the same user row. Protected requests check current version in PostgreSQL; old JWTs default to version zero. Existing in-flight requests/streams aren't forcibly interrupted. Never roll back to an older binary that ignores versions; schema ledger also rejects older versions.
- Password meter remains a dependency-free length/pattern heuristic, not zxcvbn-ts or a comprehensive compromised-password database. Eight is user-selected minimum; 15+ encouraged. Bcrypt 72-byte and 32-character bounds retained. No added paid service. 
- Tests added for policy, JWT versions and middleware; Redis and PostgreSQL integration tests, local build, CI and rollout still required. No secrets, merge or deployment.

## Legacy enrollment and login throttling
- Existing users may choose Verify existing email on the login screen. Current credentials plus a purpose-isolated enrollment OTP establish verification without another account or wallet. Users who have lost both their password and an already verified email must use a separately designed manual recovery process; no insecure bypass. Case-collision accounts require manual resolution.
- Login/enrollment requests share a Redis limit of 10 per normalized email and 60 per IP per 5 minutes when the OTP flag is on; Redis outage fails closed for these operations. Enrollment uses the non-recovery quota. This can temporarily limit legitimate users during targeted abuse; monitor before rollout.
- Still not production-ready: full browser flow testing, CI, provider failure/timing review, optional security notification after reset, and performance validation of per-request DB version lookup. Existing logout semantics still revoke refresh tokens only; password reset revokes all access and refresh tokens via auth_version. No paid dependency added. No deployment or merge.

## Review and test status
- CI's initial Go formatting failure was corrected using its formatter diff. Corrected commit passed formatting and advanced to backend integration tests; frontend advanced past lint, typecheck and unit tests to build. Final head must pass independently.
- Added disposable Redis/PostgreSQL account lifecycle, legacy enrollment, single-use OTP/grant and session-revocation tests. No real email is sent by these tests.
- Current implementation still uses a simple local strength estimate; external library integration is deferred to avoid unverified dependency/lockfile changes. No full security assurance is implied. Eight-character minimum is weaker than current password-only recommendations; keep longer passwords encouraged.
- Deployment stays blocked until all CI checks and manual browser/staging tests pass. The Oracle secret file remains untouched. Set AUTH_ENV_FILE and EMAIL_OTP_ENABLED only in a separate approved release procedure.

## CI regression fixes
The intermediate frontend quality gate and standalone runtime smoke passed. Backend CI found redundant migration DDL during ledger adoption and DB-free synthetic JWT fixtures rejected by the new account check; gateway smoke also used a synthetic account. Migration now checks catalog before DDL, the DB-free test injects an explicit test verifier, and real gateway smoke seeds its own disposable PostgreSQL account. Production continues to require the authoritative version check. Latest CI must independently validate these fixes.

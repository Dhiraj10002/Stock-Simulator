# Email OTP authentication — implementation checklist

Approved scope: email verification on signup, email OTP password recovery, password strength feedback, minimum 6 characters, zero additional paid services within free-tier limits.

## Status

The OTP package and Brevo HTTPS sender are groundwork only. Signup now accepts six characters on this branch and has a preliminary local length/pattern strength meter; zxcvbn-ts and backend denylist are still pending. Signup is now wired to feature-flagged draft routes; recovery is not wired. No production routes have been changed. Do not deploy this branch as a completed auth upgrade.

## Setup (no paid services)
- Create a Brevo Free account (300 emails/day), authenticate stock-simulator.in in DNS and verify noreply@stock-simulator.in.
- Keep BREVO_API_KEY, EMAIL_FROM_ADDRESS, EMAIL_FROM_NAME and an independent OTP_SECRET (openssl rand -hex 32) server-side. Never commit actual secrets.
- Reuse the existing Redis container and PostgreSQL. Configure a daily application cap of 280 emails, including a signup cap of 220; the remaining capacity is reserved for recovery. All other email senders must share the budget if added.
- Redis challenge service fails closed. No plaintext OTP is stored; HMAC binds code, purpose, address and challenge. Five-minute TTL, five attempts, 60-second resend cooldown, five sends per email/hour and 20 per IP/hour. Uses a single Redis instance; not Redis Cluster compatible without key design changes.
- Six characters is the requested minimum, not a recommended password-only security standard. Encourage 15+ and reject common passwords. Keep the existing bcrypt byte limit until an explicit hash migration.

## Remaining integration before merge
1. Add opt-in configuration, inject one shared Redis client and the Brevo sender; refuse production signup if OTP configuration is unavailable. Never silently fall back to unverified signup.
2. Normalize email for new accounts; resolve existing case-collision records before changing lookup/uniqueness. Do not automatically treat legacy unverified emails as trusted password-recovery factors.
3. Signup: validate and hash password before storing pending data; bind the challenge to server-owned pending data. Return opaque challenge ID, not OTP. Verify then transactionally create user, verified-email timestamp, wallet and ledger exactly once. Handle concurrency and retries safely; no account on wrong or expired OTP. Resend retains pending data, replaces old challenge, and does not permit arbitrary data substitution.
4. Recovery: return the same public response for registered and unknown email, with comparable timing; use dummy challenges where necessary. Limit verification attempts for all callers and cap sends. Only eligible verified emails may recover. Verify OTP then issue a short-lived, single-use high-entropy reset grant bound to user and purpose. Atomically update password and revoke refresh sessions. Reject old access tokens using password/token version or session revocation (current access tokens last six hours); serialize concurrent refresh/login/reset. Send confirmation subject to shared quota.
5. Add POST /auth/verify-email, /auth/resend-otp, /auth/forgot-password, /auth/verify-reset-otp, /auth/reset-password. Update Next.js gateway and sessionFetch public endpoint handling; preserve origin checks and cookie protections.
6. Update signup and reset forms with six-character minimum, confirmation where applicable, keyboard-accessible OTP, resend countdown, and password strength meter. Integrate zxcvbn-ts locally and commit the generated lockfile. Validate independently on backend; reject weak/common passwords using a local denylist. Keep current styling and login compatibility.
7. Test Redis atomicity, concurrent verification, resend, purpose isolation, exhausted quotas, expiry, Brevo errors, unknown-email enumeration, existing users, wallet idempotency, token revocation, CSRF, and full browser flows. Run Go tests, frontend tests/build and CI before review. Do not merge until tests and actual sender/DNS setup are verified.

## Signup integration (draft, not deployed)
- New optional backend-only Compose env file: AUTH_ENV_FILE. On Oracle use the staged /home/ubuntu/.config/stocksim/auth.env via explicit environment variable at deployment; never put credentials in the common .env. Add EMAIL_OTP_ENABLED=true only after complete review and testing. No flag is enabled by this commit.
- When enabled, register returns HTTP 202 and a challenge ID. The signup form verifies the code at /auth/verify-email; resend reuses the original form details through /auth/resend-otp. Account/wallet are created only after verified code, then normal login is attempted. Legacy accounts are not assumed verified. Schema migration adds nullable email_verified_at. A failed DB write after consumption requires requesting a new OTP.
- Remaining: password reset, recovery for existing accounts, session revocation, stronger password validation, Redis integration tests, gateway and browser tests, actual container egress, CI and safe rollout. Existing signup email duplication error still needs enumeration/timing review. Existing flags intentionally retain legacy behavior when off; enabling before both frontend/backend are deployed is unsupported. Do not merge or deploy yet.

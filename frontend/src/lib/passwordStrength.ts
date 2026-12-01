// Lightweight local feedback only. This is not a guessability estimator or
// backend password policy. Replace with zxcvbn-ts when dependencies are installed.
export function passwordStrength(password: string): { level: number; label: string } {
  const length = Array.from(password).length;
  if (!length) return { level: 0, label: "Enter a password" };
  const lower = password.toLowerCase();
  const obvious = /^(password|qwerty|admin|123456|letmein|welcome|iloveyou)/i.test(lower)
    || /^(.+)\1+$/u.test(lower) || new Set(Array.from(lower)).size < 3;
  if (length < 8 || obvious) return { level: 1, label: "Weak" };
  if (length < 10) return { level: 1, label: "Weak" };
  if (length < 15) return { level: 2, label: "Fair" };
  if (length < 20 || new Set(Array.from(lower)).size < 8) return { level: 3, label: "Good (length)" };
  return { level: 4, label: "Strong (length)" };
}

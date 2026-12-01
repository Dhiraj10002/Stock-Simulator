"use client";
import { BrandMark } from "@/components/brand/BrandLogo";
import { sessionFetch } from "@/lib/api";
import { trackSignup } from "@/lib/growth-analytics";
import { passwordStrength } from "@/lib/passwordStrength";

import React, { useState, useEffect, useRef } from "react";
import {
  X,
  Lock,
  Mail,
  User,
  ShieldCheck,
  CheckCircle2,
  Eye,
  EyeOff,
  Zap,
} from "lucide-react";
import { notifyAuthChanged } from "@/lib/api";
import { useToast } from "@/components/ui/ToastProvider";

interface AuthModalProps {
  isOpen: boolean;
  mode: "login" | "register";
  onClose: () => void;
  onSuccess: () => void;
}

// Harmonious oceanic chromatic palette (Electric Cyan, Sky Blue, Royal Sapphire, Mint Jade, Diamond White)
const PARTICLE_PALETTE = [
  { hex: "#06b6d4" },   // Electric Cyan
  { hex: "#0ea5e9" },  // Sky Blue
  { hex: "#3b82f6" },  // Royal Sapphire
  { hex: "#10b981" },  // Mint Jade
  { hex: "#2dd4bf" },  // Vibrant Teal
  { hex: "#ffffff" },  // Diamond White
];

export default function AuthModal({
  isOpen,
  mode: initialMode,
  onClose,
  onSuccess,
}: AuthModalProps) {
  const [mode, setMode] = useState<"login" | "register">(initialMode);
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [loading, setLoading] = useState(false);
  const [recovery, setRecovery] = useState<"" | "email" | "code" | "password" | "enroll" | "enroll-code">("");
  const [resetToken, setResetToken] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [challengeID, setChallengeID] = useState("");
  const [code, setCode] = useState("");
  const [resendAt, setResendAt] = useState(0);
  const [clock, setClock] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const { addToast } = useToast();

  const canvasRef = useRef<HTMLCanvasElement>(null);

  // Sync mode if initialMode changes
  useEffect(() => {
    queueMicrotask(() => {
      setMode(initialMode);
      setError(null);
      setRecovery("");
      setResetToken("");
      setConfirmPassword("");
      setChallengeID("");
      setCode("");
      setPassword("");
    });
  }, [initialMode, isOpen]);

  useEffect(() => {
    if (!isOpen || !challengeID) return;
    const timer = setInterval(() => setClock(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [isOpen, challengeID]);

  // Moving 3D balls background canvas for modal backdrop
  useEffect(() => {
    if (!isOpen) return;
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    // Reuse the same circle geometry and RGB colours without rebuilding paths
    // or parsing a new rgba() string for every visible particle on every frame.
    const circle = new Path2D();
    circle.arc(0, 0, 1, 0, Math.PI * 2);

    const reduced = matchMedia("(prefers-reduced-motion: reduce)");
    const mobile = matchMedia("(max-width: 767px)");
    let animId = 0;
    let width = (canvas.width = window.innerWidth);
    let height = (canvas.height = window.innerHeight);

    const onResize = () => {
      if (!canvas) return;
      width = canvas.width = window.innerWidth;
      height = canvas.height = window.innerHeight;
      restart();
    };
    window.addEventListener("resize", onResize);

    const count = mobile.matches || reduced.matches ? 80 : 240;
    const particles = Array.from({ length: count }, () => {
      const colorObj = PARTICLE_PALETTE[Math.floor(Math.random() * PARTICLE_PALETTE.length)];
      return {
        x: (Math.random() - 0.5) * 2400,
        y: (Math.random() - 0.5) * 2400,
        z: Math.random() * 1000 + 1,
        size: Math.random() * 2.6 + 0.8,
        colorHex: colorObj.hex,
      };
    });

    let lastTime = 0;
    const render = (time: number) => {
      if (document.hidden) return;
      if (time - lastTime < 33 && !reduced.matches) {
        animId = requestAnimationFrame(render);
        return;
      }
      lastTime = time;

      ctx.resetTransform();
      ctx.clearRect(0, 0, width, height);

      const fov = 400;
      const cx = width / 2;
      const cy = height / 2;
      const speed = reduced.matches ? 0 : 2.9;
      const visibleCount = count;

      for (let i = 0; i < visibleCount; i++) {
        const p = particles[i];
        p.z -= speed;
        if (p.z <= 0) {
          p.z = 1000;
          p.x = (Math.random() - 0.5) * 2400;
          p.y = (Math.random() - 0.5) * 2400;
        }

        const k = fov / p.z;
        const x = p.x * k + cx;
        const y = p.y * k + cy;

        if (x >= 0 && x <= width && y >= 0 && y <= height) {
          const alpha = Math.min(1, Math.max(0.12, (1 - p.z / 1000) * 1.35));
          const rad = Math.max(0.65, p.size * k * 0.85);

          ctx.setTransform(rad, 0, 0, rad, x, y);
          ctx.globalAlpha = alpha;
          ctx.fillStyle = p.colorHex;
          ctx.fill(circle);
        }
      }
      ctx.resetTransform();
      ctx.globalAlpha = 1;

      if (!reduced.matches) animId = requestAnimationFrame(render);
    };

    const restart = () => {
      cancelAnimationFrame(animId); lastTime = 0;
      if (!document.hidden) animId = requestAnimationFrame(render);
    };
    document.addEventListener("visibilitychange", restart);
    reduced.addEventListener("change", restart);

    // Defer start slightly so initial card paint & LCP element render smoothly on mobile CPU
    const startTimer = setTimeout(() => {
      restart();
    }, 120);

    return () => {
      clearTimeout(startTimer);
      window.removeEventListener("resize", onResize);
      document.removeEventListener("visibilitychange", restart);
      reduced.removeEventListener("change", restart);
      cancelAnimationFrame(animId);
    };
  }, [isOpen]);

  if (!isOpen) return null;
  const apiUrl = "";

  const sendSignup = async (resend = false) => {
    const res = await sessionFetch(resend ? "/auth/resend-otp" : "/auth/register", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name, email: email.trim().toLowerCase(), password }),
    });
    const body = await res.json();
    if (!res.ok || !body.success) throw new Error(body.message || "Registration failed");
    if (body.data?.verification_required) {
      if (typeof body.data.challenge_id !== "string") throw new Error("Invalid verification response");
      setChallengeID(body.data.challenge_id);
      setEmail(body.data.email);
      setCode("");
      const now = Date.now();
      setClock(now);
      setResendAt(now + 60000);
      return true;
    }
    if (resend) throw new Error("Verification is unavailable");
    return false;
  };

  const requestReset = async () => {
    const res = await sessionFetch("/auth/forgot-password", {
      method: "POST", body: JSON.stringify({ email: email.trim().toLowerCase() }),
    });
    const body = await res.json();
    if (!res.ok || !body.success || typeof body.data?.challenge_id !== "string") throw new Error(body.message || "Recovery unavailable");
    setChallengeID(body.data.challenge_id);
    setCode("");
    setRecovery("code");
    const now = Date.now();
    setClock(now);
    setResendAt(now + 60000);
  };

  const requestEnrollment = async () => {
    const res = await sessionFetch("/auth/enroll-email", { method: "POST", body: JSON.stringify({ email, password }) });
    const body = await res.json();
    if (!res.ok || !body.success || typeof body.data?.challenge_id !== "string") throw new Error(body.message || "Verification unavailable");
    setChallengeID(body.data.challenge_id);
    setCode("");
    setRecovery("enroll-code");
    const now = Date.now();
    setClock(now);
    setResendAt(now + 60000);
  };

  const resetFlow = () => {
    setRecovery("");
    setResetToken("");
    setConfirmPassword("");
    setChallengeID("");
    setCode("");
    setPassword("");
    setError(null);
  };

  const resend = async () => {
    if (loading || Date.now() < resendAt) return;
    setLoading(true);
    setError(null);
    try {
      if (recovery === "code") await requestReset();
      else if (recovery === "enroll-code") await requestEnrollment();
      else await sendSignup(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to resend code");
    } finally {
      setLoading(false);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);

    try {
      if (recovery === "enroll") {
        await requestEnrollment();
        return;
      }
      if (recovery === "enroll-code") {
        const res = await sessionFetch("/auth/verify-enrollment", { method: "POST",
          body: JSON.stringify({ email, challenge_id: challengeID, code }) });
        const body = await res.json();
        if (!res.ok || !body.success) throw new Error(body.message || "Verification failed");
        resetFlow();
        setMode("login");
        addToast("Email verified", "You can now recover your account by email. Sign in to continue.", "success");
        return;
      }
      if (recovery === "email") {
        await requestReset();
        return;
      }
      if (recovery === "code") {
        const res = await sessionFetch("/auth/verify-reset-otp", { method: "POST",
          body: JSON.stringify({ email: email.trim().toLowerCase(), challenge_id: challengeID, code }) });
        const body = await res.json();
        if (!res.ok || !body.success || typeof body.data?.reset_token !== "string") throw new Error(body.message || "Verification failed");
        setResetToken(body.data.reset_token);
        setChallengeID("");
        setCode("");
        setPassword("");
        setRecovery("password");
        return;
      }
      if (recovery === "password") {
        if (Array.from(password).length < 8 || Array.from(password).length > 32 || new TextEncoder().encode(password).length > 72) throw new Error("Use 8–32 characters, at most 72 UTF-8 bytes");
        if (password !== confirmPassword) throw new Error("Passwords do not match");
        const res = await sessionFetch("/auth/reset-password", { method: "POST",
          body: JSON.stringify({ reset_token: resetToken, password }) });
        const body = await res.json();
        if (!res.ok || !body.success) throw new Error(body.message || "Password reset failed");
        resetFlow();
        setMode("login");
        addToast("Password reset", "Sign in with your new password.", "success");
        return;
      }
      if (mode === "register") {
        if (Array.from(password).length < 8) {
          throw new Error("Password must be at least 8 characters");
        }
        if (challengeID) {
          const res = await sessionFetch("/auth/verify-email", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ email, challenge_id: challengeID, code }),
          });
          const body = await res.json();
          if (!res.ok || !body.success) throw new Error(body.message || "Verification failed");
          setChallengeID("");
          setCode("");
          setMode("login");
        } else if (await sendSignup()) {
          return;
        }
        // Count signup only after account creation.
        trackSignup();
      }

      const loginRes = await sessionFetch(`${apiUrl}/auth/login`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email: mode === "register" ? email.trim().toLowerCase() : email, password }),
      });
      const loginBody = await loginRes.json();
      if (!loginRes.ok || !loginBody.success) {
        throw new Error(loginBody.message || "Invalid email or password");
      }

      let userDisplay = name || (email === "trader@example.com" ? "Demo Scalper" : email.split("@")[0]);
      localStorage.setItem("user_name", userDisplay);
      localStorage.setItem("user_email", email);

      try {
        const meRes = await sessionFetch(`${apiUrl}/auth/me`);
        if (meRes.ok) {
          const meBody = await meRes.json();
          if (meBody?.data?.name) {
            userDisplay = meBody.data.name;
            localStorage.setItem("user_name", meBody.data.name);
          }
          if (meBody?.data?.email) {
            localStorage.setItem("user_email", meBody.data.email);
          }
        }
      } catch {
        // Fallback to name or email prefix
      }

      try {
        const currentTheme = localStorage.getItem("stock_sim_theme");
        if (mode === "register" || !currentTheme) {
          localStorage.setItem("stock_sim_theme", "light");
          if (typeof document !== "undefined") {
            const root = document.documentElement;
            root.classList.remove("dark");
            root.classList.add("light");
            root.setAttribute("data-theme", "light");
            root.style.colorScheme = "light";
          }
          window.dispatchEvent(new Event("storage"));
        }
      } catch {}

      if (mode === "register") {
        addToast("Account Created", `Welcome to Stock Simulator, ${userDisplay}!`, "success");
      } else {
        addToast("Signed In", `Welcome back, ${userDisplay}!`, "success");
      }

      notifyAuthChanged();
      onSuccess();
    } catch (err) {
      const msg = err instanceof Error ? err.message : "Authentication failed";
      setError(msg);
      addToast("Authentication Failed", msg, "error");
    } finally {
      setLoading(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-4 overflow-hidden animate-fade-in"
      style={{ backgroundColor: "rgba(3, 7, 15, 0.88)" }}
    >
      {/* 3D Global Perspective Moving Background Balls Canvas */}
      <canvas
        ref={canvasRef}
        className="absolute inset-0 pointer-events-none z-0"
      />

      {/* Atmospheric Aurora Spheres behind glass card (Harmonious Cyan & Royal Blue & Mint) */}
      <div className="absolute inset-0 pointer-events-none z-0 overflow-hidden">
        {/* Top-Left Electric Cyan Glow */}
        <div
          className="absolute -top-32 -left-32 w-[450px] h-[450px] rounded-full blur-[140px] opacity-35 animate-pulse"
          style={{ background: "radial-gradient(circle, rgba(6, 182, 212, 0.6), transparent 70%)" }}
        />
        {/* Top-Right Royal Sapphire Glow */}
        <div
          className="absolute -top-32 -right-32 w-[450px] h-[450px] rounded-full blur-[140px] opacity-30"
          style={{ background: "radial-gradient(circle, rgba(37, 99, 235, 0.55), transparent 70%)" }}
        />
        {/* Bottom Mint Jade Accent */}
        <div
          className="absolute -bottom-32 left-1/2 -translate-x-1/2 w-[500px] h-[400px] rounded-full blur-[150px] opacity-25"
          style={{ background: "radial-gradient(circle, rgba(16, 185, 129, 0.45), transparent 70%)" }}
        />
      </div>

      {/* ================= HIGH-END LUXURY FROSTED GLASS AUTH CARD ================= */}
      {/* 1px Precision Chromatic Bevel Hairline */}
      <div className="relative z-10 w-full max-w-[450px] p-[1px] rounded-[28px] bg-gradient-to-b from-cyan-400/60 via-blue-500/30 to-emerald-400/30 shadow-[0_25px_80px_rgba(0,0,0,0.9),0_0_50px_rgba(6,182,212,0.15)] transition-all">
        {/* Inner Card Body */}
        <div
          className="relative w-full rounded-[27px] overflow-hidden p-6 sm:p-7 text-slate-100"
          style={{
            background: "linear-gradient(180deg, rgba(8, 14, 26, 0.88) 0%, rgba(5, 9, 18, 0.94) 100%)",
            backdropFilter: "blur(36px) saturate(1.9)",
            WebkitBackdropFilter: "blur(36px) saturate(1.9)",
          }}
          onClick={(e) => e.stopPropagation()}
        >
          {/* Top Light-Refraction Specular Hairline */}
          <div className="absolute top-0 inset-x-0 h-px bg-gradient-to-r from-transparent via-cyan-300/80 via-white/70 to-transparent" />

          {/* Close Button */}
          <button
            onClick={onClose}
            className="absolute top-4 right-4 w-8 h-8 rounded-xl bg-white/[0.04] hover:bg-white/[0.1] border border-white/10 text-white/60 hover:text-white flex items-center justify-center transition-all cursor-pointer"
            aria-label="Close auth modal"
          >
            <X className="w-4 h-4" />
          </button>

          {/* Header Branding */}
          <div className="flex items-center gap-3.5 mb-5">
            <BrandMark className="h-11 w-11" />
            <div>
              <h2 className="text-lg sm:text-xl font-black text-white tracking-tight leading-snug">
                {mode === "login" ? (
                  <>
                    Welcome to{" "}
                    <span className="text-transparent bg-clip-text bg-gradient-to-r from-cyan-300 via-teal-200 to-emerald-300 font-extrabold">
                      Stock Simulator
                    </span>
                  </>
                ) : (
                  <>
                    Create Your{" "}
                    <span className="text-transparent bg-clip-text bg-gradient-to-r from-cyan-300 via-teal-200 to-emerald-300 font-extrabold">
                      Trading Desk
                    </span>
                  </>
                )}
              </h2>
              <p className="text-xs text-slate-400 pt-0.5">
                {mode === "login"
                  ? "Institutional paper trading with live NSE data"
                  : "Start trading with ₹10 Lakhs virtual capital"}
              </p>
            </div>
          </div>

          {/* Unified Sleek Telemetry HUD Bar (Clean, integrated, not blocky) */}
          <div className="flex items-center justify-between px-3.5 py-2 rounded-xl bg-white/[0.03] border border-white/[0.08] backdrop-blur-sm mb-5 text-[11px] font-mono">
            <div className="flex items-center gap-1.5 text-cyan-300 font-semibold">
              <Zap className="w-3.5 h-3.5 text-cyan-400 animate-pulse" />
              <span>Live Market Ticks</span>
            </div>
            <div className="h-3 w-px bg-white/10" />
            <div className="flex items-center gap-1.5 text-emerald-300 font-semibold">
              <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 shadow-[0_0_8px_rgba(16,185,129,0.8)]" />
              <span>₹10L Capital</span>
            </div>
            <div className="h-3 w-px bg-white/10" />
            <div className="flex items-center gap-1.5 text-sky-200 font-semibold">
              <ShieldCheck className="w-3.5 h-3.5 text-sky-400" />
              <span>Zero Risk</span>
            </div>
          </div>

          {/* Mode Selector Tabs (Glass Segmented Control) */}
          <div className="flex p-1 bg-black/40 rounded-xl border border-white/[0.08] mb-5">
            <button
              type="button"
              disabled={loading}
              onClick={() => {
                setMode("login");
                resetFlow();
              }}
              className={`flex-1 py-2 text-xs font-semibold rounded-lg transition-all duration-200 cursor-pointer ${
                mode === "login"
                  ? "text-white bg-gradient-to-r from-cyan-500 to-blue-600 shadow-[0_2px_12px_rgba(6,182,212,0.35),inset_0_1px_1px_rgba(255,255,255,0.4)] border border-cyan-400/40 font-bold"
                  : "text-slate-400 hover:text-white hover:bg-white/[0.04]"
              }`}
            >
              Log In
            </button>
            <button
              type="button"
              disabled={loading}
              onClick={() => {
                setMode("register");
                resetFlow();
              }}
              className={`flex-1 py-2 text-xs font-semibold rounded-lg transition-all duration-200 cursor-pointer ${
                mode === "register"
                  ? "text-white bg-gradient-to-r from-cyan-500 to-blue-600 shadow-[0_2px_12px_rgba(6,182,212,0.35),inset_0_1px_1px_rgba(255,255,255,0.4)] border border-cyan-400/40 font-bold"
                  : "text-slate-400 hover:text-white hover:bg-white/[0.04]"
              }`}
            >
              Sign Up
            </button>
          </div>

          {/* Error Alert */}
          {error && (
            <div className="mb-4 p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-xs flex items-center gap-2 animate-shake">
              <span className="w-2 h-2 rounded-full bg-rose-400 shrink-0" />
              <span>{error}</span>
            </div>
          )}

          {/* Main Form */}
          <form onSubmit={handleSubmit} className="space-y-3.5">
            {recovery === "email" ? (
              <div className="space-y-3">
                <p className="text-sm font-semibold text-white">Forgot password?</p>
                <p className="text-xs text-slate-400">If your account has a verified email, we will send a code.</p>
                <label htmlFor="recovery-email" className="text-xs text-slate-300">Email address</label>
                <input id="recovery-email" type="email" autoComplete="email" required value={email} onChange={e => setEmail(e.target.value)} className="w-full rounded-xl border border-white/10 bg-white/5 p-3 text-white" />
                <button type="button" disabled={loading} onClick={resetFlow} className="text-xs text-cyan-300">Back to login</button>
              </div>
            ) : recovery === "password" ? (
              <div className="space-y-3">
                <p className="text-sm font-semibold text-white">Create a new password</p>
                <label htmlFor="reset-password" className="text-xs text-slate-300">New password</label>
                <input id="reset-password" type={showPassword ? "text" : "password"} autoComplete="new-password" required minLength={8} value={password} onChange={e => setPassword(e.target.value)} className="w-full rounded-xl border border-white/10 bg-white/5 p-3 text-white" />
                <PasswordMeter password={password} />
                <label htmlFor="confirm-reset" className="text-xs text-slate-300">Confirm new password</label>
                <input id="confirm-reset" type={showPassword ? "text" : "password"} autoComplete="new-password" required value={confirmPassword} onChange={e => setConfirmPassword(e.target.value)} className="w-full rounded-xl border border-white/10 bg-white/5 p-3 text-white" />
                <button type="button" onClick={() => setShowPassword(!showPassword)} className="text-xs text-cyan-300">{showPassword ? "Hide passwords" : "Show passwords"}</button>
                <button type="button" disabled={loading} onClick={resetFlow} className="ml-4 text-xs text-slate-300">Back to login</button>
              </div>
            ) : challengeID ? (
              <div className="space-y-3">
                <p className="text-sm font-semibold text-white">{recovery === "code" ? "Verify reset code" : "Verify your email"}</p>
                <p className="text-xs text-slate-400">{recovery === "code" ? "If eligible, a code was sent to " : "Enter the six-digit code sent to "}{email}. It expires after five minutes.</p>
                <label htmlFor="signup-otp" className="text-xs text-slate-300">Verification code</label>
                <input id="signup-otp" value={code} onChange={e => setCode(e.target.value.replace(/\D/g, "").slice(0, 6))} required pattern="[0-9]{6}" inputMode="numeric" autoComplete="one-time-code" className="w-full rounded-xl border border-white/10 bg-white/5 p-3 text-center text-lg tracking-widest text-white" />
                <button type="button" disabled={loading || clock < resendAt} onClick={resend} className="text-xs text-cyan-300 disabled:opacity-50">{clock < resendAt ? `Resend in ${Math.ceil((resendAt - clock) / 1000)}s` : "Resend OTP"}</button>
                <button type="button" disabled={loading} onClick={() => { setChallengeID(""); setCode(""); setError(null); if (recovery === "code") setRecovery("email"); else if (recovery === "enroll-code") setRecovery("enroll"); }} className="ml-4 text-xs text-slate-300">Change details</button>
              </div>
            ) : <>
            {recovery === "enroll" && <p className="text-xs text-slate-300">Verify your existing account using your current email and password. This does not create a new account.</p>}
            {mode === "register" && (
              <div>
                <label className="block text-[11px] font-mono uppercase tracking-wider text-slate-300 mb-1.5 font-medium">
                  Full Name
                </label>
                <div className="relative">
                  <User className="absolute left-3.5 top-3 w-4 h-4 text-cyan-400/80" />
                  <input
                    type="text"
                    required
                    placeholder="Dhiraj"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    className="w-full pl-10 pr-3.5 py-2.5 bg-white/[0.03] border border-white/10 hover:border-white/20 focus:border-cyan-400/70 focus:bg-cyan-950/15 focus:shadow-[0_0_20px_rgba(6,182,212,0.18)] focus:outline-none rounded-xl text-xs text-white placeholder-slate-500 transition-all"
                  />
                </div>
              </div>
            )}

            <div>
              <label className="block text-[11px] font-mono uppercase tracking-wider text-slate-300 mb-1.5 font-medium">
                Email Address
              </label>
              <div className="relative">
                <Mail className="absolute left-3.5 top-3 w-4 h-4 text-cyan-400/80" />
                <input
                  type="email"
                  required
                  placeholder="trader@example.com"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  className="w-full pl-10 pr-3.5 py-2.5 bg-white/[0.03] border border-white/10 hover:border-white/20 focus:border-cyan-400/70 focus:bg-cyan-950/15 focus:shadow-[0_0_20px_rgba(6,182,212,0.18)] focus:outline-none rounded-xl text-xs text-white placeholder-slate-500 transition-all"
                />
              </div>
            </div>

            <div>
              <div className="flex items-center justify-between mb-1.5">
                <label className="block text-[11px] font-mono uppercase tracking-wider text-slate-300 font-medium">
                  Password
                </label>
              </div>
              <div className="relative">
                <Lock className="absolute left-3.5 top-3 w-4 h-4 text-cyan-400/80" />
                <input
                  type={showPassword ? "text" : "password"}
                  required
                  minLength={mode === "register" ? 8 : undefined}
                  placeholder={mode === "register" ? "Minimum 8 characters" : "••••••••"}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  className="w-full pl-10 pr-10 py-2.5 bg-white/[0.03] border border-white/10 hover:border-white/20 focus:border-cyan-400/70 focus:bg-cyan-950/15 focus:shadow-[0_0_20px_rgba(6,182,212,0.18)] focus:outline-none rounded-xl text-xs text-white placeholder-slate-500 transition-all"
                />
                <button
                  type="button"
                  onClick={() => setShowPassword(!showPassword)}
                  className="absolute right-3 top-2.5 p-0.5 text-slate-400 hover:text-cyan-300 transition-colors cursor-pointer"
                  title={showPassword ? "Hide password" : "Show password"}
                >
                  {showPassword ? (
                    <EyeOff className="w-4 h-4" />
                  ) : (
                    <Eye className="w-4 h-4" />
                  )}
                </button>
              </div>
              {mode === "register" && (
                <PasswordMeter password={password} />
              )}
            </div>


            {mode === "login" && (recovery === "enroll" ? <button type="button" disabled={loading} onClick={resetFlow} className="text-xs text-cyan-300">Back to login</button> : <div className="flex flex-wrap justify-between gap-2"><button type="button" disabled={loading} onClick={() => { resetFlow(); setRecovery("email"); }} className="text-xs text-cyan-300">Forgot password?</button><button type="button" disabled={loading} onClick={() => { resetFlow(); setRecovery("enroll"); }} className="text-xs text-cyan-300">Verify existing email</button></div>)}
            </>}
            {/* Main CTA Submit Button (Electric Cyan ➔ Royal Sapphire Gradient) */}
            <button
              type="submit"
              disabled={loading}
              className="relative w-full mt-2 py-3 rounded-xl text-white font-extrabold text-xs sm:text-sm tracking-wide border border-cyan-300/40 shadow-[inset_0_1px_1px_rgba(255,255,255,0.6),0_4px_22px_rgba(6,182,212,0.4),0_0_35px_rgba(37,99,235,0.25)] hover:shadow-[inset_0_1px_1px_rgba(255,255,255,0.8),0_6px_30px_rgba(6,182,212,0.55),0_0_45px_rgba(37,99,235,0.35)] transition-all duration-200 hover:scale-[1.01] active:scale-[0.99] cursor-pointer flex items-center justify-center gap-2 overflow-hidden disabled:opacity-50 disabled:cursor-not-allowed"
              style={{
                background: "linear-gradient(135deg, #06b6d4 0%, #0284c7 48%, #2563eb 100%)",
              }}
            >
              {/* Top specular hairline */}
              <div className="absolute top-0 inset-x-0 h-px bg-gradient-to-r from-transparent via-white/80 to-transparent pointer-events-none" />

              {loading ? (
                <div className="w-4 h-4 border-2 border-white border-t-transparent rounded-full animate-spin" />
              ) : (
                <>
                  <ShieldCheck className="w-4 h-4 text-cyan-100" />
                  <span className="drop-shadow-[0_1px_2px_rgba(0,0,0,0.5)]">
                    {recovery === "email" || recovery === "enroll" ? "Send OTP" : recovery === "password" ? "Reset Password" : challengeID ? "Verify & Continue" : mode === "login" ? "Sign In & Continue" : "Create Account & Continue"}
                  </span>
                </>
              )}
            </button>
          </form>

          {/* Footer Notes with Subtle Specular Divider */}
          <div className="mt-5 pt-4 border-t border-white/[0.08] relative">
            <div className="text-center text-[11px] text-slate-400 flex items-center justify-center gap-1.5">
              <CheckCircle2 className="w-3.5 h-3.5 text-emerald-400 shrink-0" />
              <span>Institutional paper trading desk • ₹10L zero-risk capital</span>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}


function PasswordMeter({ password }: { password: string }) {
  const { level, label } = passwordStrength(password);
  const color = ["bg-slate-700", "bg-rose-400", "bg-amber-400", "bg-lime-400", "bg-emerald-400"][level];
  return (
    <div className="mt-2 space-y-1" aria-live="polite">
      <div className="flex gap-1" aria-hidden="true">
        {[1, 2, 3, 4].map(segment => <span key={segment} className={`h-1 flex-1 rounded-full ${segment <= level ? color : "bg-slate-700"}`} />)}
      </div>
      <p className="text-[10px] text-slate-300">{label} · Minimum 8 characters; 15+ recommended</p>
      <p className="text-[10px] text-slate-400">Use a long, unique password and avoid common phrases.</p>
    </div>
  );
}

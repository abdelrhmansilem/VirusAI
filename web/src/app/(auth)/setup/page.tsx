"use client";

import { Suspense, useEffect, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { AlertTriangle, CheckCircle2, KeyRound, Lock, ShieldAlert, Sparkles, Terminal } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { VirusAiLogo } from "@/components/brand/logo";
import { api } from "@/lib/api";
import { auth } from "@/lib/auth";

function SetupForm() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [setupToken, setSetupToken] = useState("");
  const [manualTokenMode, setManualTokenMode] = useState(false);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [checking, setChecking] = useState(true);
  const [unavailable, setUnavailable] = useState(false);

  useEffect(() => {
    // 1. Check if token was passed via URL query parameter (Desktop auto-redirect)
    const tokenParam = searchParams.get("token");
    if (tokenParam) {
      setSetupToken(tokenParam);
    } else if (typeof window !== "undefined" && (window as any).virusai?.getInitialState) {
      // 2. Or from Electron preload bridge
      (window as any).virusai.getInitialState().then((state: any) => {
        if (state?.setupToken) {
          setSetupToken(state.setupToken);
        }
      }).catch(() => undefined);
    }

    api
      .authStatus()
      .then(({ initialized }) => {
        if (initialized) router.replace("/login");
      })
      .catch((err) => {
        setError(err instanceof Error ? err.message : "Unable to reach the VirusAI engine");
        setUnavailable(true);
      })
      .finally(() => setChecking(false));
  }, [router, searchParams]);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (password !== confirm) {
      setError("Passwords do not match");
      return;
    }
    if (password.length < 12) {
      setError("Master password must be at least 12 characters");
      return;
    }
    setLoading(true);
    setError("");
    try {
      const { token } = await api.initPassword(password, setupToken.trim());
      auth.setToken(token);
      router.replace("/ide");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Workspace initialization failed");
    } finally {
      setLoading(false);
    }
  }

  if (checking) {
    return (
      <div className="flex min-h-dvh items-center justify-center bg-[#0B0B0C] text-[#8A8D93] font-mono text-xs">
        <div className="flex items-center gap-3">
          <span className="size-2 rounded-full bg-[#C8102E] animate-ping" />
          <span>PROBING VIRUSAI ENVIRONMENT...</span>
        </div>
      </div>
    );
  }

  const hasAutoToken = Boolean(setupToken && !manualTokenMode);

  return (
    <div className="relative flex min-h-dvh w-full items-center justify-center bg-[#0B0B0C] px-4 py-8 font-sans overflow-hidden selection:bg-[#C8102E]/30 selection:text-white">
      {/* Background Cyber Grid */}
      <div
        className="pointer-events-none absolute inset-0 opacity-[0.04]"
        style={{
          backgroundImage:
            "linear-gradient(#8A8D93 1px, transparent 1px), linear-gradient(to right, #8A8D93 1px, transparent 1px)",
          backgroundSize: "32px 32px",
        }}
      />
      <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(circle_at_center,transparent_0%,#0B0B0C_85%)]" />

      {/* Atmospheric Glowing Accent */}
      <div className="pointer-events-none absolute -top-40 left-1/2 -translate-x-1/2 size-96 rounded-full bg-[#C8102E]/10 blur-[120px]" />

      {/* Central Setup Container */}
      <div className="relative w-full max-w-md rounded-2xl border border-white/10 bg-[#111215]/95 p-8 shadow-[0_20px_50px_rgba(0,0,0,0.85)] backdrop-blur-xl">
        {/* Top Accent Strip */}
        <div className="absolute inset-x-8 top-0 h-[2px] bg-gradient-to-r from-transparent via-[#C8102E] to-transparent shadow-[0_0_12px_#C8102E]" />

        {/* Brand Header */}
        <div className="mb-6 text-center">
          <div className="mb-3 flex justify-center">
            <VirusAiLogo size={52} />
          </div>

          <div className="inline-flex items-center gap-2 rounded-full border border-white/10 bg-black/40 px-3 py-1 text-[11px] font-mono tracking-wider text-[#8A8D93]">
            <span className="size-1.5 rounded-full bg-[#C8102E] shadow-[0_0_6px_#C8102E]" />
            WORKSPACE INITIALIZATION
          </div>

          <h1 className="mt-3 text-2xl font-extrabold tracking-tight text-white">
            VIRUS<span className="text-[#C8102E]">AI</span>
          </h1>
          <p className="mt-1 text-xs font-mono text-[#8A8D93]">
            {unavailable
              ? "ENGINE GATEWAY OFFLINE"
              : "CONFIGURE PRIMARY OPERATOR CREDENTIALS"}
          </p>
        </div>

        {unavailable ? (
          <div className="space-y-5">
            <div className="rounded-lg border border-[#C8102E]/30 bg-[#C8102E]/10 p-4 text-xs text-[#ff5c72] leading-relaxed">
              <div className="flex items-center gap-2 font-semibold text-white mb-1">
                <ShieldAlert className="size-4 text-[#C8102E]" />
                Connection Notice
              </div>
              {error || "The VirusAI backend service or database cluster is not currently responding on 127.0.0.1:8790."}
              <p className="mt-2 text-[11px] text-[#8A8D93]">
                Ensure PostgreSQL is active and start the application via the desktop launcher or terminal.
              </p>
            </div>
            <Button
              type="button"
              className="h-11 w-full bg-[#C8102E] hover:bg-[#a00d24] text-white font-medium text-xs shadow-[0_0_15px_rgba(200,16,46,0.25)]"
              onClick={() => window.location.reload()}
            >
              RECHECK GATEWAY STATUS
            </Button>
          </div>
        ) : (
          <form onSubmit={handleSubmit} className="space-y-4">
            {hasAutoToken ? (
              <div className="flex items-center justify-between rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3.5 py-2.5 text-xs text-emerald-400">
                <div className="flex items-center gap-2">
                  <CheckCircle2 className="size-4 text-emerald-400" />
                  <span className="font-mono text-[11px] font-medium tracking-wide">
                    Desktop Setup Token Verified
                  </span>
                </div>
                <button
                  type="button"
                  onClick={() => setManualTokenMode(true)}
                  className="text-[10px] text-[#8A8D93] hover:text-white underline transition-colors"
                >
                  Manual Entry
                </button>
              </div>
            ) : (
              <div className="space-y-1.5">
                <Label htmlFor="setup-token" className="text-xs font-mono uppercase tracking-wider text-[#8A8D93]">
                  Server Setup Token
                </Label>
                <div className="relative">
                  <Input
                    id="setup-token"
                    value={setupToken}
                    onChange={(e) => setSetupToken(e.target.value)}
                    placeholder="Paste token from console / clipboard"
                    autoFocus
                    autoComplete="off"
                    className="h-11 border-white/10 bg-black/60 pl-10 text-xs text-white placeholder-[#8A8D93]/40 focus-visible:border-[#C8102E] focus-visible:ring-1 focus-visible:ring-[#C8102E] font-mono"
                  />
                  <KeyRound className="absolute left-3.5 top-1/2 size-4 -translate-y-1/2 text-[#8A8D93]" />
                </div>
              </div>
            )}

            <div className="space-y-1.5">
              <Label htmlFor="password" className="text-xs font-mono uppercase tracking-wider text-[#8A8D93]">
                Master Operator Password
              </Label>
              <div className="relative">
                <Input
                  id="password"
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="At least 12 characters"
                  autoComplete="new-password"
                  autoFocus={hasAutoToken}
                  className="h-11 border-white/10 bg-black/60 pl-10 text-xs text-white placeholder-[#8A8D93]/40 focus-visible:border-[#C8102E] focus-visible:ring-1 focus-visible:ring-[#C8102E]"
                />
                <Lock className="absolute left-3.5 top-1/2 size-4 -translate-y-1/2 text-[#8A8D93]" />
              </div>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="confirm" className="text-xs font-mono uppercase tracking-wider text-[#8A8D93]">
                Confirm Password
              </Label>
              <div className="relative">
                <Input
                  id="confirm"
                  type="password"
                  value={confirm}
                  onChange={(e) => setConfirm(e.target.value)}
                  placeholder="Repeat master password"
                  autoComplete="new-password"
                  className="h-11 border-white/10 bg-black/60 pl-10 text-xs text-white placeholder-[#8A8D93]/40 focus-visible:border-[#C8102E] focus-visible:ring-1 focus-visible:ring-[#C8102E]"
                />
                <Lock className="absolute left-3.5 top-1/2 size-4 -translate-y-1/2 text-[#8A8D93]" />
              </div>
            </div>

            {error && (
              <div className="flex items-center gap-2 rounded-lg border border-[#C8102E]/30 bg-[#C8102E]/10 p-3 text-xs text-[#ff5c72]">
                <AlertTriangle className="size-4 shrink-0 text-[#C8102E]" />
                <span>{error}</span>
              </div>
            )}

            <Button
              type="submit"
              disabled={loading || !password || !confirm || (!setupToken && !hasAutoToken)}
              className="mt-2 h-11 w-full bg-[#C8102E] hover:bg-[#a00d24] text-white font-medium text-xs tracking-wider uppercase shadow-[0_0_20px_rgba(200,16,46,0.35)] transition-all disabled:opacity-50"
            >
              {loading ? (
                <div className="flex items-center gap-2">
                  <span className="size-2 rounded-full bg-white animate-ping" />
                  INITIALIZING WORKSPACE...
                </div>
              ) : (
                <div className="flex items-center gap-2">
                  <Sparkles className="size-3.5" />
                  INITIALIZE VIRUSAI WORKSPACE
                </div>
              )}
            </Button>
          </form>
        )}

        <div className="mt-8 border-t border-white/5 pt-4 text-center">
          <div className="flex items-center justify-center gap-2 text-[10px] font-mono text-[#8A8D93]/60">
            <Terminal className="size-3 text-[#C8102E]" />
            <span>VIRUSAI ZERO-TRUST SECURITY ENGINE</span>
          </div>
        </div>
      </div>
    </div>
  );
}

export default function SetupPage() {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-dvh items-center justify-center bg-[#0B0B0C] text-[#8A8D93] font-mono text-xs">
          <div className="flex items-center gap-3">
            <span className="size-2 rounded-full bg-[#C8102E] animate-ping" />
            <span>LOADING SETUP ENVIRONMENT...</span>
          </div>
        </div>
      }
    >
      <SetupForm />
    </Suspense>
  );
}

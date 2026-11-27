"use client";

import { useEffect, useRef, useState } from "react";

import { useRouter } from "next/navigation";

import { AlertTriangle, Lock, Radio, Shield, ShieldCheck, Terminal } from "lucide-react";

import { VirusAiLogo } from "@/components/brand/logo";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogClose, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";
import { auth } from "@/lib/auth";

export default function LoginPage() {
  const router = useRouter();
  const [username, setUsername] = useState("virusai");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [checking, setChecking] = useState(true);
  const [agreed, setAgreed] = useState(true);
  const [termsOpen, setTermsOpen] = useState(false);
  const [keepSignedIn, setKeepSignedIn] = useState(false);
  const [autoLoginAvailable, setAutoLoginAvailable] = useState(false);
  const [readToEnd, setReadToEnd] = useState(true);
  const termsBodyRef = useRef<HTMLDivElement>(null);

  function handleTermsScroll() {
    const el = termsBodyRef.current;
    if (!el) return;
    if (el.scrollTop + el.clientHeight >= el.scrollHeight - 8) setReadToEnd(true);
  }

  useEffect(() => {
    if (!termsOpen) return;
    const el = termsBodyRef.current;
    if (el && el.scrollHeight <= el.clientHeight + 8) setReadToEnd(true);
  }, [termsOpen]);

  useEffect(() => {
    const bridge = typeof window !== "undefined" ? window.virusai : undefined;
    const getAuto = bridge?.app?.getAutoLogin;
    if (typeof getAuto === "function") {
      setAutoLoginAvailable(true);
      void getAuto()
        .then((v) => setKeepSignedIn(Boolean(v)))
        .catch(() => setKeepSignedIn(false));
    }
  }, []);

  useEffect(() => {
    const token = auth.getToken();
    if (token) {
      auth.setToken(token);
      window.location.replace("/ide");
      return;
    }
    fetch("/api/auth/me", { credentials: "same-origin" })
      .then((res) => {
        if (res.ok) {
          window.location.replace("/ide");
        }
      })
      .catch(() => undefined);

    api
      .authStatus()
      .then(({ initialized }) => {
        if (!initialized) router.replace("/setup");
      })
      .catch(() => setError("Backend engine is initializing or reconnecting..."))
      .finally(() => setChecking(false));
  }, [router]);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (!agreed) {
      setError("Please accept the VirusAI Rules of Engagement");
      return;
    }
    setLoading(true);
    setError("");
    try {
      // Backend validates password and checks internal account
      const { token } = await api.login("VirusAI", password);
      auth.setToken(token);
      window.location.replace("/ide");
    } catch {
      setError("Invalid security credentials. Check password and retry.");
    } finally {
      setLoading(false);
    }
  }

  if (checking) {
    return (
      <div className="flex min-h-dvh items-center justify-center bg-[#0B0B0C] text-[#8A8D93] font-mono text-sm">
        <div className="flex items-center gap-3">
          <span className="size-2 rounded-full bg-[#C8102E] animate-ping" />
          <span>INITIALIZING VIRUSAI WORKSPACE...</span>
        </div>
      </div>
    );
  }

  return (
    <div className="relative flex min-h-dvh w-full items-center justify-center bg-[#0B0B0C] px-4 py-8 font-sans overflow-hidden selection:bg-[#C8102E]/30 selection:text-white">
      {/* Background Cyber Grid & Vignette */}
      <div
        className="pointer-events-none absolute inset-0 opacity-[0.04]"
        style={{
          backgroundImage:
            "linear-gradient(#8A8D93 1px, transparent 1px), linear-gradient(to right, #8A8D93 1px, transparent 1px)",
          backgroundSize: "32px 32px",
        }}
      />
      <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(circle_at_center,transparent_0%,#0B0B0C_85%)]" />

      {/* Decorative Glow Blobs */}
      <div className="pointer-events-none absolute -top-40 left-1/2 -translate-x-1/2 size-96 rounded-full bg-[#C8102E]/10 blur-[120px]" />

      {/* Main Terminal Card */}
      <div className="relative w-full max-w-md rounded-2xl border border-white/10 bg-[#0F0F12]/90 p-8 shadow-[0_20px_50px_rgba(0,0,0,0.8)] backdrop-blur-xl transition-all">
        {/* Top Accent Line */}
        <div className="absolute inset-x-8 top-0 h-[2px] bg-gradient-to-r from-transparent via-[#C8102E] to-transparent shadow-[0_0_12px_#C8102E]" />

        {/* Header Badge & Title */}
        <div className="mb-8 text-center">
          <div className="mb-3 flex justify-center">
            <VirusAiLogo size={52} />
          </div>

          <div className="inline-flex items-center gap-2 rounded-full border border-white/10 bg-black/40 px-3 py-1 text-xs font-mono tracking-wider text-[#8A8D93]">
            <span className="size-1.5 rounded-full bg-[#C8102E] shadow-[0_0_6px_#C8102E]" />
            OFFENSIVE WORKSPACE v0.1
          </div>

          <h1 className="mt-4 text-3xl font-extrabold tracking-tight text-white">
            VIRUS<span className="text-[#C8102E]">AI</span>
          </h1>
          <p className="mt-1 text-xs font-medium uppercase tracking-widest text-[#8A8D93]">
            Penetration Testing & Bug Hunting IDE
          </p>
        </div>

        {/* Login Form */}
        <form onSubmit={handleSubmit} className="space-y-5">
          <div className="space-y-2">
            <Label htmlFor="username" className="text-xs font-mono uppercase tracking-wider text-[#8A8D93]">
              Operator Identity
            </Label>
            <div className="relative">
              <Input
                id="username"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                className="h-11 border-white/10 bg-black/50 pl-10 text-sm text-white placeholder-[#8A8D93]/50 focus-visible:border-[#C8102E] focus-visible:ring-1 focus-visible:ring-[#C8102E]"
                placeholder="operator / alias"
              />
              <Terminal className="absolute left-3.5 top-1/2 size-4 -translate-y-1/2 text-[#8A8D93]" />
            </div>
          </div>

          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <Label htmlFor="password" className="text-xs font-mono uppercase tracking-wider text-[#8A8D93]">
                Access Key / Password
              </Label>
            </div>
            <div className="relative">
              <Input
                id="password"
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Enter password..."
                autoFocus
                autoComplete="current-password"
                className="h-11 border-white/10 bg-black/50 pl-10 text-sm text-white placeholder-[#8A8D93]/50 focus-visible:border-[#C8102E] focus-visible:ring-1 focus-visible:ring-[#C8102E]"
              />
              <Lock className="absolute left-3.5 top-1/2 size-4 -translate-y-1/2 text-[#8A8D93]" />
            </div>
          </div>

          {/* Keep me signed in (desktop bridge only) */}
          {autoLoginAvailable && (
            <div className="flex items-center gap-2 pt-1">
              <Checkbox
                id="keep-signed-in"
                checked={keepSignedIn}
                onCheckedChange={(v) => {
                  const enabled = v === true;
                  setKeepSignedIn(enabled);
                  const bridge = typeof window !== "undefined" ? window.virusai : undefined;
                  void bridge?.app?.setAutoLogin?.(enabled);
                }}
                className="border-white/20 data-[state=checked]:bg-[#C8102E] data-[state=checked]:border-[#C8102E]"
              />
              <Label htmlFor="keep-signed-in" className="text-xs text-[#8A8D93] cursor-pointer">
                Keep me signed in
              </Label>
            </div>
          )}

          {/* Rules / Terms of Engagement */}
          <div className="flex items-center gap-2 pt-1">
            <Checkbox
              id="agree-terms"
              checked={agreed}
              onCheckedChange={(v) => setAgreed(v === true)}
              className="border-white/20 data-[state=checked]:bg-[#C8102E] data-[state=checked]:border-[#C8102E]"
            />
            <Label htmlFor="agree-terms" className="text-xs text-[#8A8D93] cursor-pointer">
              I authorize strict scope compliance &{" "}
              <button
                type="button"
                onClick={() => setTermsOpen(true)}
                className="text-white underline underline-offset-4 hover:text-[#C8102E] transition-colors"
              >
                Rules of Engagement
              </button>
            </Label>
          </div>

          {/* Error Message */}
          {error && (
            <div className="flex items-center gap-2 rounded-lg border border-[#C8102E]/30 bg-[#C8102E]/10 p-3 text-xs text-[#ff5c72]">
              <AlertTriangle className="size-4 shrink-0 text-[#C8102E]" />
              <span>{error}</span>
            </div>
          )}

          {/* Submit Button */}
          <Button
            type="submit"
            disabled={loading || !password || !agreed}
            className="h-11 w-full bg-[#C8102E] hover:bg-[#a00d24] text-white font-medium shadow-[0_0_20px_rgba(200,16,46,0.3)] transition-all disabled:opacity-50"
          >
            {loading ? (
              <span className="flex items-center gap-2">
                <span className="size-3.5 rounded-full border-2 border-white/30 border-t-white animate-spin" />
                AUTHENTICATING...
              </span>
            ) : (
              "AUTHENTICATE & ENTER WORKSPACE"
            )}
          </Button>
        </form>

        {/* Footer Meta */}
        <div className="mt-8 border-t border-white/5 pt-4 text-center">
          <p className="text-[11px] font-mono text-[#8A8D93]/70">
            {"SYSTEM PROTECTED // HARD SCOPE ENFORCEMENT ACTIVE"}
          </p>
        </div>
      </div>

      {/* Rules of Engagement Modal */}
      <Dialog open={termsOpen} onOpenChange={setTermsOpen}>
        <DialogContent className="max-w-2xl border-white/10 bg-[#0F0F12] text-white">
          <DialogHeader className="border-b border-white/10 pb-4">
            <div className="flex items-center gap-3">
              <div className="flex size-10 items-center justify-center rounded-lg bg-[#C8102E]/10 text-[#C8102E]">
                <ShieldCheck className="size-5" />
              </div>
              <div>
                <DialogTitle className="text-lg font-bold tracking-tight text-white">
                  VirusAI Rules of Engagement
                </DialogTitle>
                <p className="text-xs text-[#8A8D93]">Authorized Penetration Testing & Bug Hunting Protocol</p>
              </div>
            </div>
          </DialogHeader>

          <div
            ref={termsBodyRef}
            onScroll={handleTermsScroll}
            className="max-h-[50vh] space-y-4 overflow-y-auto pr-2 text-xs leading-relaxed text-[#8A8D93]"
          >
            <div className="rounded-lg border border-white/10 bg-black/40 p-3 text-white/90">
              VirusAI is a local, self-contained Offensive Security Workspace and IDE designed exclusively for
              authorized penetration testing, bug bounty hunting, security research, and vulnerability verification.
            </div>

            <section className="space-y-1">
              <h4 className="font-semibold text-white">1. Authorized Target Scope</h4>
              <p>
                Every engagement conducted through VirusAI must operate strictly within written client authorization,
                explicit bug bounty program scope, or private test labs.
              </p>
            </section>

            <section className="space-y-1">
              <h4 className="font-semibold text-white">2. Scope Guard Mechanism</h4>
              <p>
                VirusAI employs hard egress controls preventing out-of-scope traffic interception and unpermitted
                exploitation actions. Tampering with internal safety barriers is prohibited.
              </p>
            </section>

            <section className="space-y-1">
              <h4 className="font-semibold text-white">3. Data Privacy & Local Sovereignty</h4>
              <p>
                All captured traffic, evidence snapshots, and validated findings remain exclusively on your local
                workstation. No telemetry or target data is dispatched to external servers.
              </p>
            </section>
          </div>

          <DialogFooter className="border-t border-white/10 pt-4">
            <DialogClose asChild>
              <Button
                type="button"
                className="bg-[#C8102E] hover:bg-[#a00d24] text-white text-xs font-semibold"
                onClick={() => {
                  setAgreed(true);
                  setError("");
                }}
              >
                ACKNOWLEDGE & ACCEPT
              </Button>
            </DialogClose>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

import React from "react";

interface LogoProps {
  className?: string;
  size?: number;
  glow?: boolean;
}

export function VirusAiLogo({ className = "", size = 36, glow = true }: LogoProps) {
  return (
    <div className={`relative inline-flex items-center justify-center ${className}`}>
      {glow && (
        <div
          className="absolute rounded-full bg-[#C8102E]/25 blur-md"
          style={{ width: size * 1.2, height: size * 1.2 }}
        />
      )}
      <svg
        width={size}
        height={size}
        viewBox="0 0 100 100"
        fill="none"
        xmlns="http://www.w3.org/2000/svg"
        className="relative"
      >
        {/* Hexagonal cyber shield outer frame */}
        <polygon
          points="50,6 90,26 90,74 50,94 10,74 10,26"
          stroke="#8A8D93"
          strokeWidth="3.5"
          strokeOpacity="0.4"
          className="fill-slate-200/60 dark:fill-[#0B0B0C] stroke-slate-400/50 dark:stroke-[#8A8D93]/40"
        />

        {/* Inner tactical hexagon */}
        <polygon
          points="50,14 82,30 82,70 50,86 18,70 18,30"
          stroke="#C8102E"
          strokeWidth="2.5"
          strokeOpacity="0.8"
          fill="none"
        />

        {/* Central V / Chevron offensive symbol */}
        <path d="M32 34 L50 68 L68 34" stroke="#C8102E" strokeWidth="5" strokeLinecap="round" strokeLinejoin="round" />

        {/* Tactical Crosshair / Core lines */}
        <line
          x1="50"
          y1="20"
          x2="50"
          y2="28"
          stroke="#8A8D93"
          strokeWidth="2.5"
          strokeLinecap="round"
          className="stroke-slate-500 dark:stroke-[#8A8D93]"
        />
        <line
          x1="50"
          y1="74"
          x2="50"
          y2="82"
          stroke="#8A8D93"
          strokeWidth="2.5"
          strokeLinecap="round"
          className="stroke-slate-500 dark:stroke-[#8A8D93]"
        />
        <line
          x1="22"
          y1="50"
          x2="28"
          y2="50"
          stroke="#8A8D93"
          strokeWidth="2.5"
          strokeLinecap="round"
          className="stroke-slate-500 dark:stroke-[#8A8D93]"
        />
        <line
          x1="72"
          y1="50"
          x2="78"
          y2="50"
          stroke="#8A8D93"
          strokeWidth="2.5"
          strokeLinecap="round"
          className="stroke-slate-500 dark:stroke-[#8A8D93]"
        />

        {/* Glowing Apex Center Node */}
        <circle cx="50" cy="50" r="4.5" fill="#C8102E" />
        <circle cx="50" cy="50" r="2" fill="#FFFFFF" />
      </svg>
    </div>
  );
}

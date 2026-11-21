"use client";

import * as React from "react";

import { Check, Copy } from "lucide-react";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";

import { workspaceFileUrl } from "@/lib/virusai";

interface MarkdownPreviewProps {
  content: string;
  className?: string;
  currentFilePath?: string;
}

export function MarkdownPreview({ content, className = "", currentFilePath = "" }: MarkdownPreviewProps) {
  return (
    <div
      className={`prose prose-invert max-w-none text-xs leading-relaxed text-[#c9cdd4] selection:bg-[#C8102E]/30 selection:text-white ${className}`}
    >
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        components={{
          h1: ({ children }) => (
            <h1 className="mt-4 mb-2 text-lg font-bold tracking-tight text-white border-b border-white/10 pb-1.5 flex items-center gap-2">
              <span className="h-4 w-1 bg-[#C8102E] rounded-full inline-block" />
              {children}
            </h1>
          ),
          h2: ({ children }) => (
            <h2 className="mt-4 mb-2 text-sm font-semibold tracking-tight text-white border-b border-white/5 pb-1">
              {children}
            </h2>
          ),
          h3: ({ children }) => (
            <h3 className="mt-3 mb-1 text-xs font-semibold text-zinc-200 uppercase tracking-wider">{children}</h3>
          ),
          p: ({ children }) => <p className="mb-2 leading-relaxed text-[#c0c4cc]">{children}</p>,
          ul: ({ children }) => <ul className="mb-2 ml-4 list-disc space-y-1 text-[#c0c4cc]">{children}</ul>,
          ol: ({ children }) => <ol className="mb-2 ml-4 list-decimal space-y-1 text-[#c0c4cc]">{children}</ol>,
          li: ({ children }) => <li className="leading-relaxed">{children}</li>,
          hr: () => <hr className="my-3 border-white/10" />,
          blockquote: ({ children }) => (
            <blockquote className="my-2 border-l-2 border-[#C8102E] bg-white/[0.03] px-3 py-1.5 text-xs text-[#8A8D93] italic rounded-r">
              {children}
            </blockquote>
          ),
          table: ({ children }) => (
            <div className="my-3 overflow-x-auto rounded border border-white/10 bg-[#07080A]">
              <table className="w-full text-left border-collapse text-[11px]">{children}</table>
            </div>
          ),
          thead: ({ children }) => (
            <thead className="border-b border-white/10 bg-white/[0.04] text-white">{children}</thead>
          ),
          th: ({ children }) => <th className="px-3 py-1.5 font-medium">{children}</th>,
          td: ({ children }) => <td className="border-t border-white/5 px-3 py-1.5 text-[#8A8D93]">{children}</td>,
          code({ className, children, ...props }) {
            const match = /language-(\w+)/.exec(className || "");
            const codeString = String(children).replace(/\n$/, "");
            const isInline = !match && !codeString.includes("\n");

            if (isInline) {
              return (
                <code
                  className="rounded bg-black/60 px-1.5 py-0.5 font-mono text-[11px] text-[#ff667a] border border-white/10"
                  {...props}
                >
                  {children}
                </code>
              );
            }

            return <CodeBlock language={match ? match[1] : ""} code={codeString} />;
          },
          img: ({ src, alt }: { src?: string | Blob; alt?: string }) => {
            const rawSrc = typeof src === "string" ? src : "";
            let resolvedSrc = rawSrc;
            // Resolve relative paths (e.g. ./img/shot.png or img/shot.png or notes/img/shot.png)
            if (
              rawSrc &&
              !rawSrc.startsWith("http://") &&
              !rawSrc.startsWith("https://") &&
              !rawSrc.startsWith("data:")
            ) {
              let cleanRel = rawSrc.replace(/^\.\//, "");
              if (currentFilePath && !cleanRel.startsWith("notes/")) {
                const dir = currentFilePath.split("/").slice(0, -1).join("/");
                if (dir) cleanRel = `${dir}/${cleanRel}`;
              }
              resolvedSrc = workspaceFileUrl(cleanRel);
            }
            return (
              <div className="my-3 rounded-lg border border-white/10 bg-black/40 p-1.5 inline-block max-w-full">
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src={resolvedSrc}
                  alt={alt || "Evidence"}
                  className="rounded max-h-96 object-contain"
                  onError={(e) => {
                    const target = e.currentTarget;
                    target.style.display = "none";
                    const fallback = target.nextElementSibling as HTMLElement;
                    if (fallback) fallback.style.display = "flex";
                  }}
                />
                <div className="hidden items-center gap-2 p-3 text-[11px] text-amber-400 bg-amber-400/10 rounded">
                  <span>Image unavailable: {rawSrc}</span>
                </div>
                {alt && <div className="mt-1 text-center font-mono text-[10px] text-[#8A8D93]">{alt}</div>}
              </div>
            );
          },
        }}
      >
        {content}
      </ReactMarkdown>
    </div>
  );
}

function CodeBlock({ language, code }: { language: string; code: string }) {
  const [copied, setCopied] = React.useState(false);

  const copy = () => {
    navigator.clipboard.writeText(code);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div className="relative my-3 rounded-lg border border-white/10 bg-[#07080A] overflow-hidden">
      <div className="flex items-center justify-between border-b border-white/5 bg-white/[0.03] px-3 py-1 font-mono text-[10px] text-[#8A8D93]">
        <span className="uppercase">{language || "text"}</span>
        <button
          type="button"
          onClick={copy}
          className="flex items-center gap-1 hover:text-white transition-colors"
          title="Copy code"
        >
          {copied ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
          <span>{copied ? "COPIED" : "COPY"}</span>
        </button>
      </div>
      <pre className="p-3 overflow-x-auto font-mono text-[11px] leading-relaxed text-[#c0c4cc]">
        <code>{code}</code>
      </pre>
    </div>
  );
}

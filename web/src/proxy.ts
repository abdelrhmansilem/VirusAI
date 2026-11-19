import type { NextRequest } from "next/server";
import { NextResponse } from "next/server";

import { authCookieNames } from "@/lib/auth-cookie";

const AUTH_PAGES = ["/login", "/setup"];

export function proxy(request: NextRequest) {
  // Mock demo: allowed in development only; production builds strictly enforce authentication (FR-SH-012).
  if (process.env.NODE_ENV !== "production" && process.env.NEXT_PUBLIC_MOCK === "1") {
    return NextResponse.next();
  }

  const { pathname } = request.nextUrl;
  const token = authCookieNames()
    .map((name) => request.cookies.get(name)?.value)
    .find((value) => Boolean(value));
  const isAuthPage = AUTH_PAGES.some((p) => pathname === p || pathname.startsWith(`${p}/`));

  // Not logged in → redirect to the login page
  if (!token && !isAuthPage) {
    return NextResponse.redirect(new URL("/login", request.url));
  }

  // Logged in while visiting the login/setup pages → redirect to the main UI
  if (token && isAuthPage) {
    return NextResponse.redirect(new URL("/function/tasks", request.url));
  }

  return NextResponse.next();
}

// Next.js convention compatibility
export const middleware = proxy;

export const config = {
  // Skip Next.js internal routes, API routes, favicon, and static files under public/ (images, fonts, etc.)
  matcher: [
    "/((?!_next/static|_next/image|favicon\\.ico|api/|.*\\.(?:png|jpg|jpeg|gif|webp|svg|ico|woff2?|ttf|otf)$).*)",
  ],
};

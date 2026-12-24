import { NextRequest, NextResponse } from "next/server";

export const dynamic = "force-dynamic";

const HOP_BY_HOP_HEADERS = new Set([
  "connection",
  "keep-alive",
  "proxy-authenticate",
  "proxy-authorization",
  "te",
  "trailer",
  "transfer-encoding",
  "upgrade",
  "host",
  "content-length",
]);

function resolveInternalApiBaseUrl(): string {
  const raw = (
    process.env.API_INTERNAL_BASE_URL ||
    process.env.NEXT_PUBLIC_API_BASE_URL ||
    "http://localhost:8080"
  ).trim();
  if (!raw || raw.toLowerCase() === "same-origin") {
    return "http://backend:8080";
  }
  return raw.replace(/\/+$/, "");
}

async function proxyToBackend(request: NextRequest): Promise<NextResponse> {
  const upstreamBase = resolveInternalApiBaseUrl();
  const upstreamUrl = `${upstreamBase}${request.nextUrl.pathname}${request.nextUrl.search}`;

  const forwardHeaders = new Headers();
  request.headers.forEach((value, key) => {
    if (!HOP_BY_HOP_HEADERS.has(key.toLowerCase())) {
      forwardHeaders.set(key, value);
    }
  });

  // Preserve original client host/proto hints when behind Dokploy Traefik.
  const proto = request.headers.get("x-forwarded-proto") || request.nextUrl.protocol.replace(":", "");
  if (proto) {
    forwardHeaders.set("x-forwarded-proto", proto);
  }

  const hasBody = request.method !== "GET" && request.method !== "HEAD";
  const body = hasBody ? await request.arrayBuffer() : undefined;

  let upstreamResp: Response;
  try {
    upstreamResp = await fetch(upstreamUrl, {
      method: request.method,
      headers: forwardHeaders,
      body,
      redirect: "manual",
      cache: "no-store",
    });
  } catch {
    return NextResponse.json(
      {
        error: {
          code: "bad_gateway",
          message: "Backend API tidak dapat dijangkau melalui jaringan internal.",
        },
      },
      { status: 502 },
    );
  }

  const responseHeaders = new Headers();
  upstreamResp.headers.forEach((value, key) => {
    const lower = key.toLowerCase();
    if (!HOP_BY_HOP_HEADERS.has(lower) && lower !== "set-cookie") {
      responseHeaders.set(key, value);
    }
  });

  // Preserve every Set-Cookie header (e.g. clearing OAuth state cookie + setting session cookie).
  const setCookies =
    typeof upstreamResp.headers.getSetCookie === "function"
      ? upstreamResp.headers.getSetCookie()
      : [];
  for (const cookie of setCookies) {
    responseHeaders.append("set-cookie", cookie);
  }

  const responseBody =
    upstreamResp.status === 204 || upstreamResp.status === 304
      ? null
      : await upstreamResp.arrayBuffer();

  return new NextResponse(responseBody, {
    status: upstreamResp.status,
    statusText: upstreamResp.statusText,
    headers: responseHeaders,
  });
}

export const GET = proxyToBackend;
export const POST = proxyToBackend;
export const PUT = proxyToBackend;
export const PATCH = proxyToBackend;
export const DELETE = proxyToBackend;
export const OPTIONS = proxyToBackend;
export const HEAD = proxyToBackend;

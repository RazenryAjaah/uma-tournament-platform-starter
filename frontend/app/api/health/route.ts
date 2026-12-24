import { NextResponse } from "next/server";

export function GET() {
  return NextResponse.json(
    {
      status: "ok",
      service: "uma-tournament-web",
    },
    { status: 200 },
  );
}

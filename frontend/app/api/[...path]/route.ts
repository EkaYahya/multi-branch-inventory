import { NextRequest } from "next/server";

const endpoint = /^(auth\/(login|me)|stock|transfers(?:\/\d+(?:\/(?:approve|ship|receive|cancel))?)?|healthz)$/;

async function relay(request: NextRequest, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  const resource = path.join("/");

  if (!endpoint.test(resource)) {
    return Response.json({ code: "not_found", message: "Endpoint tidak ditemukan." }, { status: 404 });
  }

  const api = (process.env.INVENTORY_API_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");
  const upstream = resource === "healthz" ? resource : `api/${resource}`;
  const headers = new Headers();
  for (const key of ["authorization", "content-type"]) {
    const value = request.headers.get(key);
    if (value) headers.set(key, value);
  }

  try {
    const response = await fetch(`${api}/${upstream}`, {
      method: request.method,
      headers,
      body: request.method === "POST" ? await request.text() : undefined,
      cache: "no-store",
      redirect: "error",
      signal: AbortSignal.timeout(15_000),
    });

    return new Response(response.body, {
      status: response.status,
      headers: {
        "cache-control": "no-store",
        "content-type": response.headers.get("content-type") ?? "application/json",
        "x-content-type-options": "nosniff",
      },
    });
  } catch {
    return Response.json(
      { code: "api_unavailable", message: "API inventaris tidak dapat dihubungi. Coba lagi." },
      { status: 502 },
    );
  }
}

export { relay as GET, relay as POST };

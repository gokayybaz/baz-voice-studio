import { describe, expect, it, vi } from "vitest";

import {
  ApiError,
  createApiClient,
  checkModelHub,
  DEFAULT_API_URL,
  fetchModel,
  fetchModels,
  fetchSystemHealth,
  type Health,
} from "./client";

const health: Health = {
  status: "ok",
  service: "baz-api",
  version: "0.1.0",
  commit: "abc1234",
  started_at: "2026-12-13T19:37:01Z",
  uptime_seconds: 3,
  checks: [{ name: "postgres", status: "ok", critical: true, latency_ms: 0.77 }],
};

function mockFetch(status: number, body: unknown) {
  return vi.fn<typeof fetch>(async () =>
    Response.json(body, { status, headers: { "Content-Type": "application/json; charset=utf-8" } }),
  );
}

describe("fetchSystemHealth", () => {
  it("varsayılan adresteki health uç noktasını çağırır ve raporu döndürür", async () => {
    const fetchMock = mockFetch(200, { data: health, meta: { request_id: "r1" } });
    const result = await fetchSystemHealth(createApiClient({ fetch: fetchMock }));

    expect(result).toEqual(health);
    const request = fetchMock.mock.calls[0]?.[0] as Request;
    expect(request.url).toBe(`${DEFAULT_API_URL}/system/health`);
    expect(request.method).toBe("GET");
  });

  it("503 yanıtındaki 'down' raporunu hata değil rapor olarak döndürür", async () => {
    const down: Health = {
      ...health,
      status: "down",
      checks: [
        {
          name: "postgres",
          status: "fail",
          critical: true,
          latency_ms: 0.2,
          error: "kontrol başarısız",
        },
      ],
    };
    const fetchMock = mockFetch(503, { data: down, meta: { request_id: "r2" } });

    await expect(fetchSystemHealth(createApiClient({ fetch: fetchMock }))).resolves.toEqual(down);
  });

  it("standart hata yanıtını ApiError'a çevirir", async () => {
    const fetchMock = mockFetch(404, {
      error: { code: "NOT_FOUND", message: "İstenen kaynak bulunamadı.", request_id: "r3" },
    });

    const error = await fetchSystemHealth(createApiClient({ fetch: fetchMock })).catch(
      (e: unknown) => e,
    );
    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ status: 404, code: "NOT_FOUND", requestId: "r3" });
  });

  it("ağ hatasını anlaşılır bir ApiError'a çevirir", async () => {
    const fetchMock = vi.fn<typeof fetch>(async () => {
      throw new TypeError("fetch failed");
    });

    await expect(fetchSystemHealth(createApiClient({ fetch: fetchMock }))).rejects.toMatchObject({
      code: "NETWORK_ERROR",
      status: 0,
    });
  });

  it("verilen adresi kullanır", async () => {
    const fetchMock = mockFetch(200, { data: health, meta: { request_id: "r4" } });
    await fetchSystemHealth(
      createApiClient({ baseUrl: "http://127.0.0.1:9999/api/v1", fetch: fetchMock }),
    );

    expect((fetchMock.mock.calls[0]?.[0] as Request).url).toBe(
      "http://127.0.0.1:9999/api/v1/system/health",
    );
  });
});

describe("fetchModels", () => {
  it("liste parametrelerini virgülle ayrılmış tek parametre olarak gönderir", async () => {
    const fetchMock = mockFetch(200, { data: [], meta: { request_id: "m1" } });
    await fetchModels(
      {
        task: "tts",
        language: "tr",
        language_support: ["official"],
        device: "mps",
        device_status: ["verified", "claimed", "untested"],
        q: "100%",
      },
      createApiClient({ fetch: fetchMock }),
    );
    const url = new URL((fetchMock.mock.calls[0]?.[0] as Request).url);
    expect(url.pathname).toBe("/api/v1/models");
    expect(url.searchParams.getAll("device_status")).toEqual(["verified,claimed,untested"]);
    expect(url.searchParams.get("language_support")).toBe("official");
    expect(url.searchParams.get("q")).toBe("100%"); // kodlanarak gönderilir, API 400 vermez
    expect(url.search).toContain("q=100%25");
  });

  it("filtre yokken sorgu dizgesi eklemez", async () => {
    const fetchMock = mockFetch(200, { data: [], meta: { request_id: "m2" } });
    await fetchModels({}, createApiClient({ fetch: fetchMock }));
    expect((fetchMock.mock.calls[0]?.[0] as Request).url).toBe(`${DEFAULT_API_URL}/models`);
  });
});

describe("fetchModel", () => {
  it("anahtarı yola kodlayarak yazar ve 404'ü ApiError'a çevirir", async () => {
    const fetchMock = mockFetch(404, {
      error: { code: "NOT_FOUND", message: "Model bulunamadı.", request_id: "m3" },
    });
    const error = await fetchModel("a/b", createApiClient({ fetch: fetchMock })).catch(
      (e: unknown) => e,
    );
    expect((fetchMock.mock.calls[0]?.[0] as Request).url).toBe(`${DEFAULT_API_URL}/models/a%2Fb`);
    expect(error).toMatchObject({ status: 404, code: "NOT_FOUND" });
  });
});

describe("checkModelHub", () => {
  it("POST ile çağırır ve güncellenmiş ayrıntıyı döndürür", async () => {
    const fetchMock = mockFetch(200, { data: { key: "xtts-v2" }, meta: { request_id: "h1" } });
    const result = await checkModelHub("xtts-v2", createApiClient({ fetch: fetchMock }));
    const request = fetchMock.mock.calls[0]?.[0] as Request;
    expect(request.method).toBe("POST");
    expect(request.url).toBe(`${DEFAULT_API_URL}/models/xtts-v2/hub-check`);
    expect(result).toEqual({ key: "xtts-v2" });
  });
});

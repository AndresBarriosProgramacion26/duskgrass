var __defProp = Object.defineProperty;
var __name = (target, value) => __defProp(target, "name", { value, configurable: true });

// worker.js
var KEEP_DAYS = 90;
var MOST_BYTES = 32 * 1024;
var MOST_A_DAY = 2e3;
var MOST_LINES = 200;
var NAMES = {
  used: /^(open\.[a-z]+|do\.[a-z0-9-]+)$/,
  faults: /^((page|bar):([a-z0-9_-]+\.js:[0-9]{1,6}|promise)|(do|web)\.[a-z0-9-]+|bar\.missing|broke|fail)$/,
  times: /^(do\.[a-z0-9-]+|(page|bar)\.stall|bar\.switch|start\.page|sheet\.ask)$/
};
var whole = /* @__PURE__ */ __name((n) => Number.isSafeInteger(n) && n >= 0, "whole");
var only = /* @__PURE__ */ __name((o, keys) => !!o && typeof o === "object" && !Array.isArray(o) && Object.keys(o).every((k) => keys.includes(k)), "only");
function clean(s) {
  if (!only(s, ["build", "windows", "days", "used", "faults", "times"])) return null;
  if (!/^([0-9a-f]{8}|unknown)$/.test(s.build) || !/^Windows 1[01], build [0-9]{4,6}$/.test(s.windows) || !whole(s.days) || s.days > 31) return null;
  const out = { build: s.build, windows: s.windows, days: s.days };
  for (const [list, name] of Object.entries(NAMES)) {
    if (!Array.isArray(s[list]) || s[list].length > MOST_LINES) return null;
    out[list] = [];
    for (const l of s[list]) {
      if (!only(l, ["name", "n", "avgMs", "maxMs", "slow"]) || typeof l.name !== "string" || l.name.length > 60 || !name.test(l.name)) return null;
      const line = { name: l.name, n: l.n };
      for (const k of ["avgMs", "maxMs", "slow"]) if (l[k] !== void 0) line[k] = l[k];
      if (!Object.entries(line).every(([k, v]) => k === "name" || whole(v))) return null;
      out[list].push(line);
    }
  }
  return out;
}
__name(clean, "clean");
var answer = /* @__PURE__ */ __name((status) => new Response(null, { status }), "answer");
var dayOf = /* @__PURE__ */ __name((ms) => new Date(ms).toISOString().slice(0, 10), "dayOf");
async function small(request) {
  const parts = [];
  let size = 0;
  for await (const part of request.body || []) {
    if ((size += part.length) > MOST_BYTES) return null;
    parts.push(part);
  }
  return new Response(new Blob(parts)).text();
}
__name(small, "small");
var worker_default = {
  async fetch(request, env) {
    if (new URL(request.url).pathname !== "/usage") return answer(404);
    if (request.method !== "POST") return answer(405);
    if (request.headers.get("Content-Type") !== "application/json") return answer(415);
    const body = await small(request);
    if (body === null) return answer(413);
    let summary = null;
    try {
      summary = clean(JSON.parse(body));
    } catch {
    }
    if (!summary) return answer(400);
    const day = dayOf(Date.now());
    const r = await env.DB.prepare("INSERT INTO usage (day, summary) SELECT ?1, ?2 WHERE (SELECT COUNT(*) FROM usage WHERE day = ?1) < ?3").bind(day, JSON.stringify(summary), MOST_A_DAY).run();
    return answer(r.meta.changes ? 204 : 429);
  },
  async scheduled(_, env) {
    await env.DB.prepare("DELETE FROM usage WHERE day < ?1").bind(dayOf(Date.now() - KEEP_DAYS * 864e5)).run();
  }
};

// ../../../../root/.npm/_npx/c943b712072b77c4/node_modules/wrangler/templates/middleware/middleware-ensure-req-body-drained.ts
var drainBody = /* @__PURE__ */ __name(async (request, env, _ctx, middlewareCtx) => {
  try {
    return await middlewareCtx.next(request, env);
  } finally {
    try {
      if (request.body !== null && !request.bodyUsed) {
        const reader = request.body.getReader();
        while (!(await reader.read()).done) {
        }
      }
    } catch (e) {
      console.error("Failed to drain the unused request body.", e);
    }
  }
}, "drainBody");
var middleware_ensure_req_body_drained_default = drainBody;

// ../../../../root/.npm/_npx/c943b712072b77c4/node_modules/wrangler/templates/middleware/middleware-scheduled.ts
var scheduled = /* @__PURE__ */ __name(async (request, env, _ctx, middlewareCtx) => {
  const url = new URL(request.url);
  if (url.pathname === "/__scheduled") {
    const cron = url.searchParams.get("cron") ?? "";
    await middlewareCtx.dispatch("scheduled", { cron });
    return new Response("Ran scheduled event");
  }
  const resp = await middlewareCtx.next(request, env);
  if (request.headers.get("referer")?.endsWith("/__scheduled") && url.pathname === "/favicon.ico" && resp.status === 500) {
    return new Response(null, { status: 404 });
  }
  return resp;
}, "scheduled");
var middleware_scheduled_default = scheduled;

// ../../../../root/.npm/_npx/c943b712072b77c4/node_modules/wrangler/templates/middleware/middleware-miniflare3-json-error.ts
function reduceError(e) {
  return {
    name: e?.name,
    message: e?.message ?? String(e),
    stack: e?.stack,
    cause: e?.cause === void 0 ? void 0 : reduceError(e.cause)
  };
}
__name(reduceError, "reduceError");
var jsonError = /* @__PURE__ */ __name(async (request, env, _ctx, middlewareCtx) => {
  try {
    return await middlewareCtx.next(request, env);
  } catch (e) {
    const error = reduceError(e);
    const body = JSON.stringify(error);
    const headers = {
      "Content-Type": "application/json",
      "MF-Experimental-Error-Stack": "true"
    };
    const encoded = encodeURIComponent(body);
    if (encoded.length <= 8192) {
      headers["MF-Experimental-Error-Stack-Payload"] = encoded;
    }
    return new Response(body, { status: 500, headers });
  }
}, "jsonError");
var middleware_miniflare3_json_error_default = jsonError;

// .wrangler/tmp/bundle-dJr84C/middleware-insertion-facade.js
var __INTERNAL_WRANGLER_MIDDLEWARE__ = [
  middleware_ensure_req_body_drained_default,
  middleware_scheduled_default,
  middleware_miniflare3_json_error_default
];
var middleware_insertion_facade_default = worker_default;

// ../../../../root/.npm/_npx/c943b712072b77c4/node_modules/wrangler/templates/middleware/common.ts
var __facade_middleware__ = [];
function __facade_register__(...args) {
  __facade_middleware__.push(...args.flat());
}
__name(__facade_register__, "__facade_register__");
function __facade_invokeChain__(request, env, ctx, dispatch, middlewareChain) {
  const [head, ...tail] = middlewareChain;
  const middlewareCtx = {
    dispatch,
    next(newRequest, newEnv) {
      return __facade_invokeChain__(newRequest, newEnv, ctx, dispatch, tail);
    }
  };
  return head(request, env, ctx, middlewareCtx);
}
__name(__facade_invokeChain__, "__facade_invokeChain__");
function __facade_invoke__(request, env, ctx, dispatch, finalMiddleware) {
  return __facade_invokeChain__(request, env, ctx, dispatch, [
    ...__facade_middleware__,
    finalMiddleware
  ]);
}
__name(__facade_invoke__, "__facade_invoke__");

// .wrangler/tmp/bundle-dJr84C/middleware-loader.entry.ts
var __Facade_ScheduledController__ = class ___Facade_ScheduledController__ {
  constructor(scheduledTime, cron, noRetry) {
    this.scheduledTime = scheduledTime;
    this.cron = cron;
    this.#noRetry = noRetry;
  }
  scheduledTime;
  cron;
  static {
    __name(this, "__Facade_ScheduledController__");
  }
  #noRetry;
  noRetry() {
    if (!(this instanceof ___Facade_ScheduledController__)) {
      throw new TypeError("Illegal invocation");
    }
    this.#noRetry();
  }
};
function wrapExportedHandler(worker) {
  if (__INTERNAL_WRANGLER_MIDDLEWARE__ === void 0 || __INTERNAL_WRANGLER_MIDDLEWARE__.length === 0) {
    return worker;
  }
  for (const middleware of __INTERNAL_WRANGLER_MIDDLEWARE__) {
    __facade_register__(middleware);
  }
  const fetchDispatcher = /* @__PURE__ */ __name(function(request, env, ctx) {
    if (worker.fetch === void 0) {
      throw new Error("Handler does not export a fetch() function.");
    }
    return worker.fetch(request, env, ctx);
  }, "fetchDispatcher");
  return {
    ...worker,
    fetch(request, env, ctx) {
      const dispatcher = /* @__PURE__ */ __name(function(type, init) {
        if (type === "scheduled" && worker.scheduled !== void 0) {
          const controller = new __Facade_ScheduledController__(
            Date.now(),
            init.cron ?? "",
            () => {
            }
          );
          return worker.scheduled(controller, env, ctx);
        }
      }, "dispatcher");
      return __facade_invoke__(request, env, ctx, dispatcher, fetchDispatcher);
    }
  };
}
__name(wrapExportedHandler, "wrapExportedHandler");
function wrapWorkerEntrypoint(klass) {
  if (__INTERNAL_WRANGLER_MIDDLEWARE__ === void 0 || __INTERNAL_WRANGLER_MIDDLEWARE__.length === 0) {
    return klass;
  }
  for (const middleware of __INTERNAL_WRANGLER_MIDDLEWARE__) {
    __facade_register__(middleware);
  }
  return class extends klass {
    #fetchDispatcher = /* @__PURE__ */ __name((request, env, ctx) => {
      this.env = env;
      this.ctx = ctx;
      if (super.fetch === void 0) {
        throw new Error("Entrypoint class does not define a fetch() function.");
      }
      return super.fetch(request);
    }, "#fetchDispatcher");
    #dispatcher = /* @__PURE__ */ __name((type, init) => {
      if (type === "scheduled" && super.scheduled !== void 0) {
        const controller = new __Facade_ScheduledController__(
          Date.now(),
          init.cron ?? "",
          () => {
          }
        );
        return super.scheduled(controller);
      }
    }, "#dispatcher");
    fetch(request) {
      return __facade_invoke__(
        request,
        this.env,
        this.ctx,
        this.#dispatcher,
        this.#fetchDispatcher
      );
    }
  };
}
__name(wrapWorkerEntrypoint, "wrapWorkerEntrypoint");
var WRAPPED_ENTRY;
if (typeof middleware_insertion_facade_default === "object") {
  WRAPPED_ENTRY = wrapExportedHandler(middleware_insertion_facade_default);
} else if (typeof middleware_insertion_facade_default === "function") {
  WRAPPED_ENTRY = wrapWorkerEntrypoint(middleware_insertion_facade_default);
}
var middleware_loader_entry_default = WRAPPED_ENTRY;
export {
  __INTERNAL_WRANGLER_MIDDLEWARE__,
  clean,
  middleware_loader_entry_default as default
};
//# sourceMappingURL=worker.js.map

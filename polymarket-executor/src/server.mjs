import http from "node:http";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { URL } from "node:url";
import dotenv from "dotenv";
import axios from "axios";
import { HttpsProxyAgent } from "https-proxy-agent";
import { SocksProxyAgent } from "socks-proxy-agent";
import { ProxyAgent, setGlobalDispatcher, Socks5ProxyAgent } from "undici";

import { ClobClient, OrderType, Side } from "@polymarket/clob-client-v2";
import { createWalletClient, http as viemHttp } from "viem";
import { privateKeyToAccount } from "viem/accounts";

const moduleDir = path.dirname(fileURLToPath(import.meta.url));
dotenv.config({ path: path.resolve(moduleDir, "../../.env"), override: true });
dotenv.config({ path: path.resolve(moduleDir, "../.env"), override: true });

const port = parseIntEnv("EXECUTOR_PORT", 8787);
const clobHost = envString("POLYMARKET_CLOB_HOST", "https://clob.polymarket.com");
const rpcUrl = envString("POLYMARKET_RPC_URL", "https://polygon-rpc.com");
const chainId = parseIntEnv("POLYMARKET_CHAIN_ID", 137);
const liveEnabled = envString("EXECUTOR_LIVE_ENABLED", "false").toLowerCase() === "true";
const sharedSecret = envString("EXECUTOR_SHARED_SECRET", "");
const maxAmount = parseFloatEnv("EXECUTOR_MAX_AMOUNT_USDC", 1);
const maxPrice = parseFloatEnv("EXECUTOR_MAX_PRICE", 0.99);
const minRoundSeconds = parseIntEnv("EXECUTOR_MIN_ROUND_SECONDS", 30);
const geoblockCheckEnabled = envString("EXECUTOR_GEOBLOCK_CHECK_ENABLED", "true").toLowerCase() !== "false";
const geoblockUrl = envString("POLYMARKET_GEOBLOCK_URL", "https://polymarket.com/api/geoblock");
const proxyProbeURL = envString("PROXY_PROBE_URL", "https://gamma-api.polymarket.com/events?limit=1");
const geoblockCacheMs = parseIntEnv("EXECUTOR_GEOBLOCK_CACHE_SECONDS", 60) * 1000;
const outboundFetchTimeoutMs = parseIntEnv("EXECUTOR_OUTBOUND_FETCH_TIMEOUT_MS", 8000);
const proxyProbeTimeoutMs = parseIntEnv("EXECUTOR_PROXY_PROBE_TIMEOUT_MS", 5000);
const proxyMaxRetries = parseIntEnv("EXECUTOR_PROXY_MAX_RETRIES", 3);
const fokRetryAttempts = parseIntEnv("EXECUTOR_FOK_RETRY_ATTEMPTS", 3);
const fokRetryDelayMs = parseIntEnv("EXECUTOR_FOK_RETRY_DELAY_MS", 1500);

let clientPromise;
let geoblockCache = null;
let clobTradingCache = null;
let proxyAgent = null;
let activeProxyURL = "";
let clobTradingAllowed = null;

await configureOutboundProxy();

const server = http.createServer(async (req, res) => {
  let startedAt = Date.now();
  try {
    const url = new URL(req.url ?? "/", `http://${req.headers.host ?? "localhost"}`);
    if (req.method === "GET" && url.pathname === "/health") {
      return writeJson(res, 200, {
        status: "ok",
        live_enabled: liveEnabled,
        clob_host: clobHost,
        chain_id: chainId,
        rpc_configured: Boolean(rpcUrl),
        geoblock_check_enabled: geoblockCheckEnabled,
        outbound_fetch_timeout_ms: outboundFetchTimeoutMs,
        https_proxy_configured: Boolean(activeProxyURL),
        active_proxy: redactProxyURL(activeProxyURL) || null,
        clob_trading_allowed: clobTradingAllowed,
      });
    }

    if (req.method !== "POST" || url.pathname !== "/orders") {
      return writeJson(res, 404, { status: "error", error_message: "not_found" });
    }

    if (sharedSecret && req.headers["x-executor-secret"] !== sharedSecret) {
      return writeJson(res, 401, { status: "error", error_message: "invalid_executor_secret" });
    }
    if (!liveEnabled) {
      return writeJson(res, 403, { status: "error", error_message: "executor_live_disabled" });
    }

    startedAt = Date.now();
    const body = await readJson(req);
    const normalized = validateOrderRequest(body);
    await assertTradingAllowed();
    const checkedPrice = await fetchBuyPrice(normalized.token_id);
    if (checkedPrice > normalized.max_price) {
      return writeJson(res, 409, {
        status: "blocked",
        error_message: "best_buy_price_exceeds_max_price",
        raw: {
          best_buy_price: checkedPrice,
          max_price: normalized.max_price,
        },
      });
    }

    const client = await getClient();
    const tickSize = await client.getTickSize(normalized.token_id);
    const negRisk = await client.getNegRisk(normalized.token_id);
    const orderType = mapOrderType(normalized.order_type);

    const response = await submitMarketOrderWithRetry(
      client,
      normalized,
      { tickSize, negRisk },
      orderType,
    );

    const errorMessage = response?.errorMsg || response?.error || "";
    if (errorMessage) {
      return writeJson(res, 502, {
        status: "error",
        error_message: String(errorMessage),
        raw: response,
      });
    }

    console.log(`order submitted in ${Date.now() - startedAt}ms token=${normalized.token_id}`);
    return writeJson(res, 200, {
      status: response?.status || "submitted",
      order_id: response?.orderID || response?.order_id || "",
      raw: response,
    });
  } catch (error) {
    console.error(`order failed in ${Date.now() - startedAt}ms: ${error?.message || error}`);
    const statusCode = error?.statusCode || 500;
    return writeJson(res, statusCode, {
      status: "error",
      error_message: error?.message || "executor_error",
    });
  }
});

server.listen(port, () => {
  console.log(`polymarket-executor listening on :${port}`);
  console.log(
    `executor outbound proxy: ${redactProxyURL(activeProxyURL) || "disabled"}; geoblock_timeout_ms=${outboundFetchTimeoutMs}`,
  );
  if (liveEnabled) {
    verifyStartupTradingAccess()
      .then(() => getClient())
      .then(() => console.log("executor clob client warmed up"))
      .catch((err) => console.error(`executor warmup failed: ${err?.message || err}`));
  }
});

async function getClient() {
  if (!clientPromise) {
    clientPromise = createClient();
  }
  return clientPromise;
}

async function createClient() {
  const privateKey = normalizePrivateKey(envString("POLYMARKET_PRIVATE_KEY", ""));
  if (!privateKey) {
    throw httpError(500, "missing_POLYMARKET_PRIVATE_KEY");
  }

  const account = privateKeyToAccount(privateKey);
  const signer = createWalletClient({
    account,
    transport: viemHttp(rpcUrl),
  });
  const signatureType = optionalIntEnv("POLYMARKET_SIGNATURE_TYPE");
  const funderAddress = envString("POLYMARKET_FUNDER_ADDRESS", "");
  const baseOptions = {
    host: clobHost,
    chain: chainId,
    signer,
    throwOnError: true,
  };
  if (signatureType !== null) {
    baseOptions.signatureType = signatureType;
  }
  if (funderAddress) {
    baseOptions.funderAddress = funderAddress;
  }

  const existingCreds = readApiCreds();
  const creds = existingCreds ?? await createOrDeriveApiCreds(baseOptions);
  return new ClobClient({ ...baseOptions, creds });
}

async function createOrDeriveApiCreds(baseOptions) {
  const l1Client = new ClobClient(baseOptions);
  try {
    return await l1Client.createApiKey();
  } catch (createError) {
    try {
      return await l1Client.deriveApiKey();
    } catch (deriveError) {
      const createMessage = createError?.message || "create_failed";
      const deriveMessage = deriveError?.message || "derive_failed";
      throw httpError(
        500,
        `could_not_create_or_derive_clob_api_key; set CLOB_API_KEY/CLOB_SECRET/CLOB_PASS_PHRASE or verify wallet/funder/signature type; create=${createMessage}; derive=${deriveMessage}`,
      );
    }
  }
}

function validateOrderRequest(body) {
  const tokenID = stringField(body, "token_id");
  const prediction = stringField(body, "prediction").toUpperCase();
  const side = stringField(body, "side").toUpperCase();
  const orderType = stringField(body, "order_type").toUpperCase();
  const amount = numberField(body, "amount");
  const requestMaxPrice = numberField(body, "max_price");

  if (prediction !== "UP" && prediction !== "DOWN") {
    throw httpError(400, "prediction_must_be_up_or_down");
  }
  if (side !== "BUY") {
    throw httpError(400, "only_buy_orders_are_supported");
  }
  if (orderType !== "FOK" && orderType !== "FAK") {
    throw httpError(400, "only_fok_or_fak_orders_are_supported");
  }
  if (amount <= 0 || amount > maxAmount) {
    throw httpError(400, "amount_outside_executor_limit");
  }
  if (requestMaxPrice <= 0 || requestMaxPrice >= 1 || requestMaxPrice > maxPrice) {
    throw httpError(400, "max_price_outside_executor_limit");
  }

  const roundEnd = Date.parse(body?.round_end ?? "");
  if (!Number.isNaN(roundEnd)) {
    const remainingMs = roundEnd - Date.now();
    if (remainingMs < minRoundSeconds * 1000) {
      throw httpError(409, "round_too_close_to_end");
    }
  }

  return {
    token_id: tokenID,
    prediction,
    side,
    order_type: orderType,
    amount,
    max_price: requestMaxPrice,
  };
}

async function fetchBuyPrice(tokenID) {
  const url = new URL("/price", clobHost);
  url.searchParams.set("token_id", tokenID);
  url.searchParams.set("side", "BUY");
  const response = await axiosRequestWithRetry("get", url.toString(), undefined, "price_check");
  const data = response.data ?? {};
  if (response.status < 200 || response.status >= 300) {
    throw httpError(502, `price_check_failed:${data?.error ?? response.status}`);
  }
  const price = Number(data?.price);
  if (!Number.isFinite(price) || price <= 0 || price >= 1) {
    throw httpError(502, "invalid_price_check_response");
  }
  return price;
}

async function assertTradingAllowed() {
  if (!geoblockCheckEnabled) {
    return;
  }
  // polymarket.com/api/geoblock is unreliable through SOCKS from Docker; CLOB is authoritative.
  if (!activeProxyURL) {
    await assertGeoblockAllowed();
  }
  await assertClobTradingAllowed();
}

async function assertGeoblockAllowed() {
  const now = Date.now();
  if (geoblockCache && now - geoblockCache.checkedAt < geoblockCacheMs) {
    if (geoblockCache.blocked) {
      throw geoblockError(geoblockCache);
    }
    return;
  }

  const data = await fetchGeoblockPayload();
  geoblockCache = {
    checkedAt: now,
    blocked: data?.blocked === true,
    country: String(data?.country ?? "").trim(),
    region: String(data?.region ?? "").trim(),
    ip: String(data?.ip ?? "").trim(),
  };

  if (geoblockCache.blocked) {
    throw geoblockError(geoblockCache);
  }
}

async function assertClobTradingAllowed() {
  const now = Date.now();
  if (clobTradingCache && now - clobTradingCache.checkedAt < geoblockCacheMs) {
    if (!clobTradingCache.allowed) {
      throw clobTradingRestrictedError(clobTradingCache);
    }
    return;
  }

  const result = await probeClobTradingAllowed(activeProxyURL || "");
  clobTradingCache = {
    checkedAt: now,
    allowed: result.ok,
    country: geoblockCache?.country ?? "",
    ip: geoblockCache?.ip ?? "",
    reason: result.reason ?? "",
  };
  clobTradingAllowed = result.ok;

  if (!result.ok) {
    throw clobTradingRestrictedError(clobTradingCache);
  }
}

async function verifyStartupTradingAccess() {
  if (!geoblockCheckEnabled) {
    return;
  }
  try {
    if (!activeProxyURL) {
      await assertGeoblockAllowed();
    }
    const result = await probeClobTradingAllowed(activeProxyURL || "");
    clobTradingAllowed = result.ok;
    if (!result.ok) {
      const via = activeProxyURL ? `proxy ${redactProxyURL(activeProxyURL)}` : "direct connection";
      console.error(
        `executor trading access check failed via ${via}: CLOB rejects order placement (${result.reason}). ` +
        "Use a residential proxy or VPS in an allowed country.",
      );
      return;
    }
    const location = [geoblockCache?.country, geoblockCache?.region].filter(Boolean).join("-") || "unknown";
    console.log(`executor trading access ok (${location}) via ${redactProxyURL(activeProxyURL) || "direct"}`);
  } catch (error) {
    clobTradingAllowed = false;
    console.error(`executor trading access check failed: ${error?.message || error}`);
  }
}

function geoblockError(geo) {
  const location = [geo.country, geo.region].filter(Boolean).join("-");
  const suffix = location ? `:${location}` : "";
  return httpError(451, `polymarket_geoblocked${suffix}`);
}

function clobTradingRestrictedError(cache) {
  const location = [cache.country, cache.region].filter(Boolean).join("-");
  const suffix = location ? `:${location}` : "";
  return httpError(
    451,
    `clob_trading_restricted${suffix}; geoblock may pass but CLOB blocks this IP — use residential proxy or VPS`,
  );
}

async function configureOutboundProxy() {
  const candidates = parseProxyList(
    resolveProxyURL(),
    envString("HTTPS_PROXIES", ""),
  );
  if (candidates.length === 0) {
    return;
  }

  for (const candidate of candidates) {
    const probe = await probeProxy(candidate);
    if (probe.ok) {
      activateProxy(candidate);
      if (probe.clobTradingAllowed === false) {
        console.warn(
          `executor proxy ${redactProxyURL(candidate)} reaches Polymarket API but CLOB trading is geo-restricted for this IP`,
        );
      }
      return;
    }
    console.warn(`executor proxy skipped ${candidate}: ${probe.reason ?? "probe_failed"}`);
  }

  const configured = resolveProxyURL();
  if (configured) {
    console.warn(
      `executor: no proxy passed gamma+CLOB trading probe; activating ${configured} anyway (orders may fail)`,
    );
    activateProxy(configured);
  }
}

function activateProxy(proxyUrl) {
  activeProxyURL = proxyUrl;
  proxyAgent = createProxyAgent(proxyUrl);
  setGlobalDispatcher(proxyAgent);
  configureAxiosProxy(proxyUrl);
}

function configureAxiosProxy(proxyUrl) {
  if (!proxyUrl) {
    return;
  }
  const agent = createNodeProxyAgent(proxyUrl);
  axios.defaults.proxy = false;
  axios.defaults.httpAgent = agent;
  axios.defaults.httpsAgent = agent;
  axios.defaults.timeout = outboundFetchTimeoutMs;
}

function createNodeProxyAgent(proxyUrl) {
  const scheme = new URL(proxyUrl).protocol.toLowerCase();
  if (scheme === "socks5:" || scheme === "socks5h:" || scheme === "socks:") {
    return new SocksProxyAgent(proxyUrl.replace(/^socks5h:/i, "socks5:"));
  }
  return new HttpsProxyAgent(proxyUrl);
}

function parseProxyList(primary, extras) {
  const seen = new Set();
  const out = [];
  for (const raw of `${extras},${primary}`.split(",")) {
    const value = raw.trim();
    if (!value || seen.has(value)) {
      continue;
    }
    seen.add(value);
    out.push(value);
  }
  return out;
}

async function probeProxy(proxyUrl) {
  try {
    const dispatcher = createProxyAgent(proxyUrl);
    const response = await fetch(proxyProbeURL, {
      dispatcher,
      headers: { Accept: "application/json" },
      signal: typeof AbortSignal?.timeout === "function"
        ? AbortSignal.timeout(proxyProbeTimeoutMs)
        : undefined,
    });
    if (!response.ok) {
      return { ok: false, reason: "gamma_probe_failed" };
    }
    const data = await response.json().catch(() => null);
    if (!Array.isArray(data) || data.length === 0) {
      return { ok: false, reason: "gamma_probe_invalid" };
    }

    const clob = await probeClobTradingAllowed(proxyUrl);
    if (!clob.ok && clob.reason !== "clob_trading_restricted") {
      return { ok: false, reason: clob.reason ?? "clob_probe_failed" };
    }
    return { ok: true, clobTradingAllowed: clob.ok };
  } catch {
    return { ok: false, reason: "proxy_probe_error" };
  }
}

async function fetchGeoblockPayload() {
  const response = await axiosRequestWithRetry("get", geoblockUrl, undefined, "geoblock_check");
  const data = response.data ?? {};
  if (response.status < 200 || response.status >= 300 || typeof data !== "object") {
    throw httpError(502, `geoblock_check_failed:${data?.error ?? response.status}`);
  }
  return data;
}

function createAxiosClient(proxyUrl, timeoutMs) {
  const options = {
    proxy: false,
    timeout: timeoutMs,
    validateStatus: () => true,
  };
  if (proxyUrl) {
    const agent = createNodeProxyAgent(proxyUrl);
    options.httpAgent = agent;
    options.httpsAgent = agent;
  } else if (activeProxyURL) {
    options.httpAgent = axios.defaults.httpAgent;
    options.httpsAgent = axios.defaults.httpsAgent;
  }
  return axios.create(options);
}

function isRetryableProxyError(error) {
  const message = String(error?.message ?? error ?? "").toLowerCase();
  return message.includes("hostunreachable")
    || message.includes("proxy rejected")
    || message.includes("econnreset")
    || message.includes("etimedout")
    || message.includes("timeout")
    || message.includes("socket hang up");
}

async function axiosRequestWithRetry(method, url, body, label, proxyUrl = activeProxyURL || "") {
  let lastError;
  for (let attempt = 1; attempt <= proxyMaxRetries; attempt++) {
    try {
      const client = createAxiosClient(proxyUrl, outboundFetchTimeoutMs);
      if (method === "post") {
        return await client.post(url, body ?? {});
      }
      return await client.get(url);
    } catch (error) {
      lastError = error;
      if (attempt >= proxyMaxRetries || !isRetryableProxyError(error)) {
        break;
      }
      await sleep(250 * attempt);
    }
  }
  if (lastError?.message) {
    throw httpError(502, `${label}_proxy_unreachable:${lastError.message}`);
  }
  throw httpError(502, `${label}_proxy_unreachable`);
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

async function probeClobTradingAllowed(proxyUrl) {
  try {
    const response = await axiosRequestWithRetry(
      "post",
      `${clobHost}/order`,
      {},
      "clob_trading_probe",
      proxyUrl,
    );
    const body = typeof response.data === "string"
      ? response.data
      : JSON.stringify(response.data ?? {});
    if (body.includes("Trading restricted")) {
      return { ok: false, reason: "clob_trading_restricted" };
    }
    if (isRetryableProxyError({ message: body })) {
      return { ok: false, reason: "clob_probe_failed" };
    }
    return { ok: true };
  } catch (error) {
    return { ok: false, reason: error?.message || "clob_probe_failed" };
  }
}

function createProxyAgent(proxyUrl) {
  const scheme = new URL(proxyUrl).protocol.toLowerCase();
  if (scheme === "socks5:" || scheme === "socks5h:" || scheme === "socks:") {
    return new Socks5ProxyAgent(proxyUrl.replace(/^socks5h:/i, "socks5:"));
  }
  return new ProxyAgent(proxyUrl);
}

function resolveProxyURL() {
  return envString("HTTPS_PROXY", "") || envString("HTTP_PROXY", "");
}

function redactProxyURL(proxyUrl) {
  if (!proxyUrl) {
    return "";
  }
  try {
    const parsed = new URL(proxyUrl);
    if (parsed.password) {
      parsed.password = "***";
    }
    if (parsed.username) {
      parsed.username = "***";
    }
    return parsed.toString();
  } catch {
    return proxyUrl.replace(/:[^:@/]+@/, ":***@");
  }
}

function isPolymarketHost(hostname) {
  const host = String(hostname ?? "").trim().toLowerCase();
  return host === "polymarket.com" || host.endsWith(".polymarket.com");
}

function shouldBypassProxy(targetURL) {
  const noProxy = envString("NO_PROXY", "");
  if (!noProxy) {
    return false;
  }
  try {
    const host = new URL(targetURL).hostname.toLowerCase();
    return noProxy
      .split(",")
      .map((entry) => entry.trim().toLowerCase())
      .filter(Boolean)
      .some((entry) => entry === "*" || entry === host || (entry.startsWith(".") && host.endsWith(entry)));
  } catch {
    return false;
  }
}

function getProxyDispatcher(targetURL) {
  if (!proxyAgent || shouldBypassProxy(targetURL)) {
    return undefined;
  }
  try {
    if (!isPolymarketHost(new URL(targetURL).hostname)) {
      return undefined;
    }
  } catch {
    return undefined;
  }
  return proxyAgent;
}

async function fetchWithTimeout(url, label) {
  const targetURL = typeof url === "string" ? url : url.toString();
  const options = {};
  const dispatcher = getProxyDispatcher(targetURL);
  if (dispatcher) {
    options.dispatcher = dispatcher;
  }
  if (
    outboundFetchTimeoutMs > 0 &&
    typeof AbortSignal !== "undefined" &&
    typeof AbortSignal.timeout === "function"
  ) {
    options.signal = AbortSignal.timeout(outboundFetchTimeoutMs);
  }

  try {
    return await fetch(url, options);
  } catch (error) {
    if (error?.name === "AbortError" || error?.name === "TimeoutError") {
      throw httpError(504, `${label}_timeout`);
    }
    throw error;
  }
}

function mapOrderType(value) {
  if (value === "FAK") {
    return OrderType.FAK;
  }
  return OrderType.FOK;
}

function isFokKillError(message) {
  const value = String(message ?? "").toLowerCase();
  return value.includes("couldn't be fully filled")
    || value.includes("fully filled or killed");
}

function shouldRetryFokKill(orderType, attempt) {
  return orderType === OrderType.FOK
    && fokRetryAttempts > 1
    && attempt < fokRetryAttempts;
}

async function submitMarketOrderWithRetry(client, normalized, marketMeta, orderType) {
  const orderPayload = {
    tokenID: normalized.token_id,
    amount: normalized.amount,
    side: Side.BUY,
    orderType,
  };

  let lastResponse;
  for (let attempt = 1; attempt <= Math.max(fokRetryAttempts, 1); attempt++) {
    try {
      const response = await client.createAndPostMarketOrder(
        orderPayload,
        marketMeta,
        orderType,
      );
      lastResponse = response;
      const errorMessage = response?.errorMsg || response?.error || "";
      if (!errorMessage) {
        if (attempt > 1) {
          console.log(`FOK order matched on attempt ${attempt} token=${normalized.token_id}`);
        }
        return response;
      }
      if (!isFokKillError(errorMessage) || !shouldRetryFokKill(orderType, attempt)) {
        return response;
      }
      console.warn(
        `FOK kill attempt ${attempt}/${fokRetryAttempts} token=${normalized.token_id}; retrying in ${fokRetryDelayMs}ms`,
      );
    } catch (error) {
      if (!isFokKillError(error?.message) || !shouldRetryFokKill(orderType, attempt)) {
        throw error;
      }
      console.warn(
        `FOK kill attempt ${attempt}/${fokRetryAttempts} token=${normalized.token_id}; retrying in ${fokRetryDelayMs}ms`,
      );
      lastResponse = { errorMsg: error?.message || "fok_order_killed" };
    }

    if (attempt < fokRetryAttempts) {
      await sleep(fokRetryDelayMs);
    }
  }

  return lastResponse;
}

function readApiCreds() {
  const key = envString("CLOB_API_KEY", "");
  const secret = envString("CLOB_SECRET", "");
  const passphrase = envString("CLOB_PASS_PHRASE", "");
  if (!key && !secret && !passphrase) {
    return null;
  }
  if (!key || !secret || !passphrase) {
    throw httpError(500, "incomplete_clob_api_credentials");
  }
  return { key, secret, passphrase };
}

function readJson(req) {
  return new Promise((resolve, reject) => {
    let body = "";
    req.setEncoding("utf8");
    req.on("data", (chunk) => {
      body += chunk;
      if (body.length > 1024 * 1024) {
        reject(httpError(413, "request_body_too_large"));
        req.destroy();
      }
    });
    req.on("end", () => {
      try {
        resolve(JSON.parse(body || "{}"));
      } catch {
        reject(httpError(400, "invalid_json"));
      }
    });
    req.on("error", reject);
  });
}

function writeJson(res, statusCode, payload) {
  res.writeHead(statusCode, { "Content-Type": "application/json" });
  res.end(JSON.stringify(payload));
}

function stringField(body, key) {
  const value = String(body?.[key] ?? "").trim();
  if (!value) {
    throw httpError(400, `missing_${key}`);
  }
  return value;
}

function numberField(body, key) {
  const value = Number(body?.[key]);
  if (!Number.isFinite(value)) {
    throw httpError(400, `invalid_${key}`);
  }
  return value;
}

function envString(key, fallback) {
  const value = process.env[key];
  return value === undefined ? fallback : value.trim();
}

function parseIntEnv(key, fallback) {
  const value = optionalIntEnv(key);
  return value === null ? fallback : value;
}

function optionalIntEnv(key) {
  const raw = envString(key, "");
  if (!raw) {
    return null;
  }
  const value = Number.parseInt(raw, 10);
  if (!Number.isFinite(value)) {
    throw new Error(`invalid env ${key}`);
  }
  return value;
}

function parseFloatEnv(key, fallback) {
  const raw = envString(key, "");
  if (!raw) {
    return fallback;
  }
  const value = Number.parseFloat(raw);
  if (!Number.isFinite(value)) {
    throw new Error(`invalid env ${key}`);
  }
  return value;
}

function normalizePrivateKey(value) {
  const trimmed = value.trim();
  if (!trimmed) {
    return "";
  }
  return trimmed.startsWith("0x") ? trimmed : `0x${trimmed}`;
}

function httpError(statusCode, message) {
  const error = new Error(message);
  error.statusCode = statusCode;
  return error;
}

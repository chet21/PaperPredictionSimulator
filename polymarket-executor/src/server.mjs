import http from "node:http";
import { URL } from "node:url";

import { ClobClient, OrderType, Side } from "@polymarket/clob-client-v2";
import { createWalletClient, http as viemHttp } from "viem";
import { privateKeyToAccount } from "viem/accounts";

const port = parseIntEnv("EXECUTOR_PORT", 8787);
const clobHost = envString("POLYMARKET_CLOB_HOST", "https://clob.polymarket.com");
const rpcUrl = envString("POLYMARKET_RPC_URL", "https://polygon-rpc.com");
const chainId = parseIntEnv("POLYMARKET_CHAIN_ID", 137);
const liveEnabled = envString("EXECUTOR_LIVE_ENABLED", "false").toLowerCase() === "true";
const sharedSecret = envString("EXECUTOR_SHARED_SECRET", "");
const maxAmount = parseFloatEnv("EXECUTOR_MAX_AMOUNT_USDC", 1);
const maxPrice = parseFloatEnv("EXECUTOR_MAX_PRICE", 0.99);
const minRoundSeconds = parseIntEnv("EXECUTOR_MIN_ROUND_SECONDS", 30);

let clientPromise;

const server = http.createServer(async (req, res) => {
  try {
    const url = new URL(req.url ?? "/", `http://${req.headers.host ?? "localhost"}`);
    if (req.method === "GET" && url.pathname === "/health") {
      return writeJson(res, 200, {
        status: "ok",
        live_enabled: liveEnabled,
        clob_host: clobHost,
        chain_id: chainId,
        rpc_configured: Boolean(rpcUrl),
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

    const body = await readJson(req);
    const normalized = validateOrderRequest(body);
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

    const response = await client.createAndPostMarketOrder(
      {
        tokenID: normalized.token_id,
        amount: normalized.amount,
        side: Side.BUY,
        orderType,
      },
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

    return writeJson(res, 200, {
      status: response?.status || "submitted",
      order_id: response?.orderID || response?.order_id || "",
      raw: response,
    });
  } catch (error) {
    const statusCode = error?.statusCode || 500;
    return writeJson(res, statusCode, {
      status: "error",
      error_message: error?.message || "executor_error",
    });
  }
});

server.listen(port, () => {
  console.log(`polymarket-executor listening on :${port}`);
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
  const response = await fetch(url);
  const data = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw httpError(502, `price_check_failed:${data?.error ?? response.status}`);
  }
  const price = Number(data?.price);
  if (!Number.isFinite(price) || price <= 0 || price >= 1) {
    throw httpError(502, "invalid_price_check_response");
  }
  return price;
}

function mapOrderType(value) {
  if (value === "FAK") {
    return OrderType.FAK;
  }
  return OrderType.FOK;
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

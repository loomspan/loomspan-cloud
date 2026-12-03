export class BrowserDisconnected extends Error {
  constructor(message = "The connection to Loomspan was lost.") { super(message); }
}

export function isGatewayFailure(response: Response) {
  if (response.status === 502 || response.status === 504) return true;
  const contentType = response.headers.get("Content-Type")?.split(";", 1)[0]?.trim().toLowerCase();
  return response.status === 503 && contentType !== "application/json";
}

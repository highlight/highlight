# SvelteKit Backend Instrumentation

This guide shows how to instrument a SvelteKit backend with [Highlight](https://highlight.io) using the `@highlight-run/node` SDK.

## Prerequisites

- A Highlight project ID (found in your Highlight dashboard)
- A SvelteKit project with `src/hooks.server.ts`

## Installation

Install the Highlight Node.js SDK:

```bash
npm install @highlight-run/node
```

## Configuration

### 1. Initialize Highlight

In `src/hooks.server.ts`, add the following import and initialization:

```ts
import { H, HIGHLIGHT_REQUEST_HEADER, NodeOptions } from '@highlight-run/node';

// Initialize Highlight with your project ID and optional configuration
H.init({
  projectID: process.env.HIGHLIGHT_PROJECT_ID!,
  serviceName: 'sveltekit-app',
  environment: process.env.NODE_ENV,
});
```

### 2. Instrument Request Handling

Update your `handle` hook to capture traces:

```ts
import { H, HIGHLIGHT_REQUEST_HEADER, NodeOptions } from '@highlight-run/node';

export async function handle({ event, resolve }) {
  // Parse incoming headers for trace correlation
  const headers = H.parseHeaders(event.request.headers);
  
  // Run with headers context
  return H.runWithHeaders(headers, async () => {
    const response = await resolve(event);
    
    // Consume any errors for error tracking
    if (response.status >= 400) {
      H.consumeError(new Error(`Client error: ${response.status}`));
    }
    
    return response;
  });
}
```

### 3. Add Headers to Responses

Ensure trace headers are propagated to client responses:

```ts
import { H, HIGHLIGHT_REQUEST_HEADER, NodeOptions } from '@highlight-run/node';

export async function handle({ event, resolve }) {
  const response = await resolve(event);
  
  // Add Highlight trace headers to responses
  const headers = H.getTraceHeaders();
  if (headers) {
    response.headers.set(HIGHLIGHT_REQUEST_HEADER, headers);
  }
  
  return response;
}
```

## Key Concepts

- **Trace Correlation**: Use `H.parseHeaders` to extract trace context from incoming requests and `H.getTraceHeaders` to propagate it in responses.
- **Error Tracking**: Use `H.consumeError` to capture errors for frontend-backend correlation.
- **Environment**: Set `environment` in `H.init` to distinguish between development, staging, and production.

## Node.js Runtime Caveats

- SvelteKit runs on Node.js, so all Node.js-specific SDK features (like `H.init` with `serviceName`) are available.
- Ensure `process.env.HIGHLIGHT_PROJECT_ID` is set in your environment.

## Next Steps

- [View the frontend instrumentation guide](../3_frontend/svelte.md) to enable full trace correlation.
- [Configure sampling rates](../../configuration/sampling.md) for performance optimization.
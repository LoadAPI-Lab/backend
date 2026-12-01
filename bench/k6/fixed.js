import http from 'k6/http';
import { textSummary } from 'https://jslib.k6.io/k6-summary/0.1.0/index.js';

function required(name) {
  const value = __ENV[name];
  if (!value) {
    throw new Error(`Environment variable ${name} is required`);
  }
  return value;
}

function positiveInt(name, fallback) {
  const raw = __ENV[name] ?? (fallback === undefined ? required(name) : String(fallback));
  const value = Number(raw);
  if (!Number.isInteger(value) || value <= 0) {
    throw new Error(`Environment variable ${name} must be a positive integer, got "${raw}"`);
  }
  return value;
}

const targetUrl = required('TARGET_URL');
const out = required('OUT');

export const options = {
  discardResponseBodies: true,
  summaryTrendStats: ['avg', 'min', 'med', 'p(50)', 'p(95)', 'p(99)', 'max'],
  thresholds: {
    'http_req_duration{expected_response:true}': ['max>=0'],
  },
  scenarios: {
    fixed: {
      executor: 'constant-arrival-rate',
      rate: positiveInt('RATE'),
      timeUnit: '1s',
      duration: `${positiveInt('DURATION')}s`,
      preAllocatedVUs: positiveInt('PRE_VUS', 100),
      maxVUs: positiveInt('MAX_VUS', 10000),
    },
  },
};

export default function () {
  http.get(targetUrl, { timeout: '10s' });
}

export function handleSummary(data) {
  return {
    [`/results/${out}`]: JSON.stringify(data, null, 2),
    stdout: textSummary(data, { indent: ' ', enableColors: false }),
  };
}

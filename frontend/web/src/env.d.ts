declare global {
  interface WindowEventMap {
    "startarot:lead": CustomEvent<{ packageLabel: string; value: number }>;
    "startarot:choose-package": CustomEvent<{ packageId: string }>;
  }
}

export {};

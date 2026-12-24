// Ambient type declaration for Wails v3's runtime module served at /wails/runtime.js.
declare module '/wails/runtime.js' {
  export interface CancellablePromise<T> extends Promise<T> {
    cancel(): void;
  }

  export const Call: {
    ByID<T = unknown>(id: number, ...args: unknown[]): CancellablePromise<T>;
    ByName<T = unknown>(name: string, ...args: unknown[]): CancellablePromise<T>;
  };

  export const Create: {
    Any: (v: unknown) => unknown;
    Array: <T>(create: (v: unknown) => T) => (v: unknown) => T[];
    Map: <K, V>(createKey: (v: unknown) => K, createValue: (v: unknown) => V) => (v: unknown) => Record<string, V>;
    Nullable: <T>(create: (v: unknown) => T) => (v: unknown) => T | null;
    ByteSlice: (v: unknown) => string;
    Struct: (fields: Record<string, unknown>) => (v: unknown) => unknown;
  };
}

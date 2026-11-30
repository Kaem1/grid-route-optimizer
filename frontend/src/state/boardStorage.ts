export interface SavedBoard {
  name: string;
  cols: number;
  rows: number;
  activeVertices: string[];
  walls: string[];
  startPoints: string[];
}

const DATABASE_NAME = "grid-route-optimizer";
const STORE_NAME = "boards";

function openDatabase(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open(DATABASE_NAME, 1);
    request.onupgradeneeded = () => {
      request.result.createObjectStore(STORE_NAME, { keyPath: "name" });
    };
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
    request.onblocked = () => reject(new Error("Baza plansz jest zablokowana przez inną kartę."));
  });
}

async function transact<T>(
  mode: IDBTransactionMode,
  operation: (store: IDBObjectStore) => IDBRequest<T>,
): Promise<T> {
  const database = await openDatabase();
  try {
    return await new Promise<T>((resolve, reject) => {
      const transaction = database.transaction(STORE_NAME, mode);
      const request = operation(transaction.objectStore(STORE_NAME));
      transaction.oncomplete = () => resolve(request.result);
      transaction.onerror = () => reject(transaction.error ?? request.error);
      transaction.onabort = () => reject(transaction.error ?? new Error("Operacja na bazie została przerwana."));
    });
  } finally {
    database.close();
  }
}

export function listBoards(): Promise<SavedBoard[]> {
  return transact("readonly", (store) => store.getAll());
}

export async function saveBoard(board: SavedBoard): Promise<void> {
  await transact("readwrite", (store) => store.add(board));
}

export async function deleteBoard(name: string): Promise<void> {
  await transact("readwrite", (store) => store.delete(name));
}

import {
  AxesHelper,
  BoxGeometry,
  Color,
  EdgesGeometry,
  GridHelper,
  Group,
  LineBasicMaterial,
  LineSegments,
  PerspectiveCamera,
  Scene,
  Vector3,
  WebGLRenderer,
} from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";

export interface Board3DDimensions {
  cols: number;
  rows: number;
  depth: number;
}

const CELL_SIZE = 1;
const BACKGROUND_COLOR = 0x000000;
const OUTLINE_COLOR = 0x4a90ff;
const FLOOR_GRID_COLOR = 0x333844;
const ZOOM_FACTOR = 1.25;

// Three.js counterpart of GridRenderer: owns the WebGL renderer, camera, orbit
// controls and render loop. It only draws the board's bounding volume for now;
// no domain logic lives here.
export class GridScene3D {
  private readonly container: HTMLElement;
  private readonly renderer: WebGLRenderer;
  private readonly scene = new Scene();
  private readonly camera = new PerspectiveCamera(50, 1, 0.1, 5000);
  private readonly controls: OrbitControls;
  private readonly resizeObserver: ResizeObserver;
  private readonly boardGroup = new Group();
  private dims: Board3DDimensions = { cols: 1, rows: 1, depth: 1 };
  private frameHandle = 0;
  private destroyed = false;

  constructor(container: HTMLElement) {
    this.container = container;
    this.scene.background = new Color(BACKGROUND_COLOR);
    this.scene.add(this.boardGroup);

    this.renderer = new WebGLRenderer({ antialias: true });
    this.renderer.setPixelRatio(window.devicePixelRatio);
    container.appendChild(this.renderer.domElement);

    this.controls = new OrbitControls(this.camera, this.renderer.domElement);
    this.controls.enableDamping = true;

    this.resizeObserver = new ResizeObserver(() => this.resize());
    this.resizeObserver.observe(container);
    this.resize();

    this.frameHandle = requestAnimationFrame(this.renderLoop);
  }

  // Board space: x = column, z = row, y = layer (up), with the board centered
  // on the origin horizontally and resting on y = 0.
  setDimensions(dims: Board3DDimensions): void {
    if (
      dims.cols === this.dims.cols &&
      dims.rows === this.dims.rows &&
      dims.depth === this.dims.depth &&
      this.boardGroup.children.length > 0
    ) {
      return;
    }
    this.dims = dims;
    this.rebuildBoard();
  }

  zoomIn(): void {
    this.dolly(1 / ZOOM_FACTOR);
  }

  zoomOut(): void {
    this.dolly(ZOOM_FACTOR);
  }

  resetView(): void {
    this.fitToGrid();
  }

  fitToGrid(): void {
    const { cols, rows, depth } = this.dims;
    const size = new Vector3(cols, depth, rows).multiplyScalar(CELL_SIZE);
    const radius = size.length() / 2;
    const distance = radius / Math.sin((this.camera.fov * Math.PI) / 360);

    const center = new Vector3(0, size.y / 2, 0);
    this.controls.target.copy(center);
    this.camera.position.copy(center).add(new Vector3(1, 0.8, 1).normalize().multiplyScalar(distance));
    this.camera.near = Math.max(distance / 100, 0.01);
    this.camera.far = distance * 20;
    this.camera.updateProjectionMatrix();
    this.controls.update();
  }

  destroy(): void {
    if (this.destroyed) return;
    this.destroyed = true;
    cancelAnimationFrame(this.frameHandle);
    this.resizeObserver.disconnect();
    this.controls.dispose();
    this.disposeBoard();
    this.renderer.dispose();
    this.renderer.domElement.remove();
  }

  private dolly(factor: number): void {
    const offset = this.camera.position.clone().sub(this.controls.target).multiplyScalar(factor);
    this.camera.position.copy(this.controls.target).add(offset);
    this.controls.update();
  }

  private rebuildBoard(): void {
    this.disposeBoard();
    const { cols, rows, depth } = this.dims;
    const width = cols * CELL_SIZE;
    const length = rows * CELL_SIZE;
    const height = depth * CELL_SIZE;

    const outline = new LineSegments(
      new EdgesGeometry(new BoxGeometry(width, height, length)),
      new LineBasicMaterial({ color: OUTLINE_COLOR }),
    );
    outline.position.set(0, height / 2, 0);
    this.boardGroup.add(outline);

    const floor = new GridHelper(Math.max(width, length), Math.max(cols, rows), FLOOR_GRID_COLOR, FLOOR_GRID_COLOR);
    this.boardGroup.add(floor);

    const axes = new AxesHelper(Math.max(width, length) / 2);
    axes.position.set(-width / 2, 0, -length / 2);
    this.boardGroup.add(axes);

    this.fitToGrid();
  }

  private disposeBoard(): void {
    for (const child of [...this.boardGroup.children]) {
      this.boardGroup.remove(child);
      const disposable = child as Partial<LineSegments> & { dispose?: () => void };
      disposable.geometry?.dispose();
      const material = disposable.material;
      if (Array.isArray(material)) material.forEach((m) => m.dispose());
      else material?.dispose();
    }
  }

  private resize(): void {
    const width = Math.max(this.container.clientWidth, 1);
    const height = Math.max(this.container.clientHeight, 1);
    this.renderer.setSize(width, height);
    this.camera.aspect = width / height;
    this.camera.updateProjectionMatrix();
  }

  private readonly renderLoop = (): void => {
    if (this.destroyed) return;
    this.controls.update();
    this.renderer.render(this.scene, this.camera);
    this.frameHandle = requestAnimationFrame(this.renderLoop);
  };
}

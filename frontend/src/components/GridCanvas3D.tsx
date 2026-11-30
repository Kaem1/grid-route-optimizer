import { forwardRef, useEffect, useImperativeHandle, useRef } from "react";
import { type Board3DDimensions, GridScene3D } from "../rendering/GridScene3D";
import type { GridCanvasHandle } from "./GridCanvas";

interface GridCanvas3DProps {
  dimensions: Board3DDimensions;
}

export const GridCanvas3D = forwardRef<GridCanvasHandle, GridCanvas3DProps>(function GridCanvas3D(
  { dimensions },
  ref,
) {
  const containerRef = useRef<HTMLDivElement>(null);
  const sceneRef = useRef<GridScene3D | null>(null);

  useImperativeHandle(ref, () => ({
    zoomIn: () => sceneRef.current?.zoomIn(),
    zoomOut: () => sceneRef.current?.zoomOut(),
    resetView: () => sceneRef.current?.resetView(),
    fitToGrid: () => sceneRef.current?.fitToGrid(),
  }));

  useEffect(() => {
    const container = containerRef.current;
    if (!container) return;

    const scene = new GridScene3D(container);
    sceneRef.current = scene;
    scene.setDimensions(dimensions);

    return () => {
      sceneRef.current = null;
      scene.destroy();
    };
    // Scene is created once; dimension changes are applied by the effect below.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    sceneRef.current?.setDimensions(dimensions);
  }, [dimensions]);

  return <div ref={containerRef} className="grid-canvas" />;
});

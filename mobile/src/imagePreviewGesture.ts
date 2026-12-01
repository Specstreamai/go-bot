export function imageDismissIntent({ dx, dy, numberActiveTouches }: { dx: number; dy: number; numberActiveTouches: number }) {
  if (numberActiveTouches !== 1 || dy < -12 || Math.abs(dx) > 12 && Math.abs(dx) >= Math.abs(dy)) return 'ignore'
  return dy > 12 && dy > Math.abs(dx) * 1.5 ? 'drag' : 'wait'
}

export function shouldDismissImage(dy: number, velocity: number, height: number) {
  return dy > Math.min(140, height * .16) || dy > 40 && velocity > .6
}

export function imageZoom(scale: number) { return Math.max(.7, Math.min(4, scale)) }

export function imagePan(x: number, y: number, scale: number, image: { width: number; height: number }, viewport: { width: number; height: number }) {
  const boundX = Math.max(0, (image.width * scale - viewport.width) / 2)
  const boundY = Math.max(0, (image.height * scale - viewport.height) / 2)
  return { x: boundX ? Math.max(-boundX, Math.min(boundX, x)) : 0, y: boundY ? Math.max(-boundY, Math.min(boundY, y)) : 0 }
}

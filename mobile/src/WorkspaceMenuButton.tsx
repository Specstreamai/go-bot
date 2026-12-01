import { Menu } from 'lucide-react-native'
import { Pressable, StyleSheet } from 'react-native'
import { useLocale } from './locale'
import { ink } from './ui'

// One foreground control stays mounted while the drawer opens and closes.
export function WorkspaceMenuButton({ onPress, expanded = false }: { onPress: () => void; expanded?: boolean }) {
  const { t } = useLocale()
  return <Pressable testID="workspace-menu-button" accessibilityRole="button" accessibilityLabel={t(expanded ? '收起会话列表' : '打开会话列表')}
    accessibilityState={{ expanded }} onPress={onPress} style={({ pressed }) => [styles.button, pressed && styles.pressed]}>
    <Menu size={21} color={ink} strokeWidth={1.65} />
  </Pressable>
}

const styles = StyleSheet.create({
  button: { width: 44, height: 44, borderRadius: 22, backgroundColor: '#fff', borderWidth: StyleSheet.hairlineWidth, borderColor: '#e7e7e7', alignItems: 'center', justifyContent: 'center' },
  pressed: { backgroundColor: '#f1f1f1' },
})

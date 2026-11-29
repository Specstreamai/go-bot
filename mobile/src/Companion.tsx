import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { Image, Pressable, StyleSheet, Text, View, type ImageProps, type ImageSourcePropType } from 'react-native'
import { File, Paths } from 'expo-file-system'
import { Check } from 'lucide-react-native'
import { companionId, companions, companionStates, companionStateNames, defaultCompanion, type CompanionId, type CompanionState } from '../../frontend/src/companions/catalog'
import { useLocale } from './locale'

const preference = new File(Paths.document, 'companion.txt')
const Context = createContext({ id: defaultCompanion, select: (_id: CompanionId) => {} })
const sources: Record<CompanionId, Record<CompanionState, ImageSourcePropType>> = {
  'curly-chick': {
    original: require('../../frontend/src/assets/companions/curly-chick/original.png'),
    thinking: require('../../frontend/src/assets/companions/curly-chick/thinking.png'),
    working: require('../../frontend/src/assets/companions/curly-chick/working.png'),
    daydreaming: require('../../frontend/src/assets/companions/curly-chick/daydreaming.png'),
  },
  'orange-cat': {
    original: require('../../frontend/src/assets/companions/orange-cat/original.png'),
    thinking: require('../../frontend/src/assets/companions/orange-cat/thinking.png'),
    working: require('../../frontend/src/assets/companions/orange-cat/working.png'),
    daydreaming: require('../../frontend/src/assets/companions/orange-cat/daydreaming.png'),
  },
  'headphone-fluff': {
    original: require('../../frontend/src/assets/companions/headphone-fluff/original.png'),
    thinking: require('../../frontend/src/assets/companions/headphone-fluff/thinking.png'),
    working: require('../../frontend/src/assets/companions/headphone-fluff/working.png'),
    daydreaming: require('../../frontend/src/assets/companions/headphone-fluff/daydreaming.png'),
  },
  'ronin-mouse': {
    original: require('../../frontend/src/assets/companions/ronin-mouse/original.png'),
    thinking: require('../../frontend/src/assets/companions/ronin-mouse/thinking.png'),
    working: require('../../frontend/src/assets/companions/ronin-mouse/working.png'),
    daydreaming: require('../../frontend/src/assets/companions/ronin-mouse/daydreaming.png'),
  },
  'mushroom-dog': {
    original: require('../../frontend/src/assets/companions/mushroom-dog/original.png'),
    thinking: require('../../frontend/src/assets/companions/mushroom-dog/thinking.png'),
    working: require('../../frontend/src/assets/companions/mushroom-dog/working.png'),
    daydreaming: require('../../frontend/src/assets/companions/mushroom-dog/daydreaming.png'),
  },
  'fan-capybara': {
    original: require('../../frontend/src/assets/companions/fan-capybara/original.png'),
    thinking: require('../../frontend/src/assets/companions/fan-capybara/thinking.png'),
    working: require('../../frontend/src/assets/companions/fan-capybara/working.png'),
    daydreaming: require('../../frontend/src/assets/companions/fan-capybara/daydreaming.png'),
  },
  'ivory-robot': {
    original: require('../../frontend/src/assets/companions/ivory-robot/original.png'),
    thinking: require('../../frontend/src/assets/companions/ivory-robot/thinking.png'),
    working: require('../../frontend/src/assets/companions/ivory-robot/working.png'),
    daydreaming: require('../../frontend/src/assets/companions/ivory-robot/daydreaming.png'),
  },
  'yellow-robot': {
    original: require('../../frontend/src/assets/companions/yellow-robot/original.png'),
    thinking: require('../../frontend/src/assets/companions/yellow-robot/thinking.png'),
    working: require('../../frontend/src/assets/companions/yellow-robot/working.png'),
    daydreaming: require('../../frontend/src/assets/companions/yellow-robot/daydreaming.png'),
  },
}

export function CompanionProvider({ children }: { children: ReactNode }) {
  const [id, setId] = useState<CompanionId>(defaultCompanion)
  const [ready, setReady] = useState(false)
  useEffect(() => {
    preference.text().then(value => setId(companionId(value.trim()))).catch(() => {}).finally(() => setReady(true))
  }, [])
  function select(next: CompanionId) {
    setId(next)
    try {
      if (!preference.exists) preference.create()
      preference.write(next)
    } catch { /* Keep the in-memory choice if local storage is unavailable. */ }
  }
  return <Context.Provider value={{ id, select }}>{ready && children}</Context.Provider>
}
export const useCompanion = () => useContext(Context)

export function CompanionImage({ character, state = 'original', ...props }: Omit<ImageProps, 'source'> & { character?: CompanionId; state?: CompanionState }) {
  const { id: selected } = useCompanion()
  const id = character ?? selected
  const [failed, setFailed] = useState(false)
  useEffect(() => setFailed(false), [id, state])
  return <Image {...props} source={sources[id][failed ? 'original' : state]} resizeMode={props.resizeMode ?? 'contain'} fadeDuration={120} onError={() => setFailed(true)} />
}

export function CompanionPicker() {
  const { t } = useLocale()
  const { id, select } = useCompanion()
  const [state, setState] = useState<CompanionState>('original')
  return <View style={styles.content}>
    <Text style={styles.hint}>{t('Choose a companion. Your choice is saved only on this device.')}</Text>
    <View style={styles.preview}>
      <CompanionImage state={state} style={styles.hero} />
      <Text style={styles.name}>{t(companions.find(item => item.id === id)!.name)}</Text>
      <View style={styles.tabs}>
        {companionStates.map(value => <Pressable key={value} accessibilityRole="button" accessibilityState={{ selected: state === value }} onPress={() => setState(value)}
          style={[styles.tab, state === value && styles.tabSelected]}><Text style={[styles.tabLabel, state === value && styles.tabLabelSelected]}>{t(companionStateNames[value])}</Text></Pressable>)}
      </View>
    </View>
    <View style={styles.grid}>
      {companions.map(item => <Pressable key={item.id} accessibilityRole="button" accessibilityLabel={t(item.name)} accessibilityState={{ selected: id === item.id }}
        onPress={() => select(item.id)} style={[styles.option, id === item.id && styles.selected]}>
        <CompanionImage character={item.id} style={styles.thumbnail} />
        <Text style={styles.label}>{t(item.name)}</Text>
        {id === item.id && <Check color="#222427" size={18} style={styles.check} />}
      </Pressable>)}
    </View>
  </View>
}

const styles = StyleSheet.create({
  content: { gap: 18, paddingBottom: 16 },
  hint: { color: '#70747a', fontSize: 13, lineHeight: 20 },
  preview: { alignItems: 'center', padding: 14, borderRadius: 20, backgroundColor: '#fff', gap: 12 },
  hero: { width: 184, height: 184 },
  name: { fontSize: 18, fontWeight: '600', color: '#17191c' },
  tabs: { flexDirection: 'row', justifyContent: 'center', flexWrap: 'wrap', gap: 5 },
  tab: { minHeight: 36, paddingVertical: 8, paddingHorizontal: 10, borderRadius: 10, backgroundColor: '#f2f3f4', borderWidth: 1, borderColor: '#f2f3f4' },
  tabSelected: { borderColor: '#222427', backgroundColor: '#fff' },
  tabLabel: { fontSize: 12, color: '#70747a' },
  tabLabelSelected: { color: '#17191c' },
  grid: { flexDirection: 'row', flexWrap: 'wrap', justifyContent: 'space-between', rowGap: 12 },
  option: { width: '48%', alignItems: 'center', padding: 10, paddingBottom: 13, borderRadius: 18, borderWidth: 1, borderColor: '#e5e7ea', backgroundColor: '#fff', gap: 8 },
  selected: { borderColor: '#222427', borderWidth: 2, padding: 9, paddingBottom: 12 },
  thumbnail: { width: '100%', height: 112 },
  label: { color: '#17191c', fontSize: 13, textAlign: 'center' },
  check: { position: 'absolute', top: 10, right: 10 },
})

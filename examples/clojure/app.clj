(ns app
  (:require [clojure.string :as str]))

(defn init []
  {:count 0
   :name ""
   :items ["apples" "bread" "coffee"]})

(defn bump [d]
  (fn [s] (update s :count + d)))

(defn add-item [s]
  (if (str/blank? (:name s))
    s
    (-> s
        (update :items conj (str/trim (:name s)))
        (assoc :name ""))))

(defn view [s]
  [:panel {}
   [:col {:gap 14 :anchor {:left 32 :top 28 :right 32}}
    [:label {:font-size 13 :color "$inkDim"} "a caution app written in Clojure, run by Glojure"]
    [:label {:font-size 44 :weight 600} (str (:count s))]
    [:row {:gap 8}
     [:button {:on-click (bump -1)} "-"]
     [:button {:primary true :on-click (bump 1)} "+"]]
    [:textfield {:value (:name s)
                 :placeholder "type a name and press Enter"
                 :on-input (fn [s v] (assoc s :name v))
                 :on-submit (fn [s _] (add-item s))}]
    [:label {:color "$inkFaint"}
     (if (str/blank? (:name s))
       "nothing typed"
       (str "hello, " (str/upper-case (:name s)) " (" (count (:name s)) " chars)"))]
    (into [:col {:gap 4}]
          (for [[i item] (map-indexed vector (:items s))]
            [:label {:key item :font-size 14} (str (inc i) ". " item)]))]])
